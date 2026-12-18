// Package command — операции invites, которые мутируют состояние.
package command

import (
	"context"
	"errors"
	"strings"
	"time"

	invitesport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/application/port"
	invitesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// defaultTTL — срок действия приглашения, если преподаватель/админ не
// указал свой. maxTTL — верхняя граница, чтобы ссылка не оставалась
// вечно активной "забытым" приглашением.
const (
	defaultTTL = 7 * 24 * time.Hour
	maxTTL     = 30 * 24 * time.Hour
)

// manualRepeatWindow — повтор именного приглашения того же email на тот же
// курс в этом окне возвращает уже созданное (см. CreateManual), даже если
// оно сразу погасилось для зарегистрированного пользователя.
const manualRepeatWindow = 10 * time.Minute

type Service struct {
	repo        invitesport.Repository
	tx          db.Transactor
	publisher   invitesport.EventPublisher
	courses     invitesport.CourseReader
	enrollments invitesport.EnrollmentEnroller
	users       invitesport.UserReader
}

func NewService(repo invitesport.Repository, tx db.Transactor, publisher invitesport.EventPublisher, coursesReader invitesport.CourseReader, enrollmentEnroller invitesport.EnrollmentEnroller, usersReader invitesport.UserReader) *Service {
	return &Service{
		repo: repo, tx: tx, publisher: publisher,
		courses: coursesReader, enrollments: enrollmentEnroller, users: usersReader,
	}
}

// resolveTTL — общая валидация срока действия для CreateManual/CreateLink:
// не указан (<=0) — берём дефолт, слишком большой — явная ошибка, а не
// молчаливое обрезание.
func resolveTTL(ttl time.Duration) (time.Duration, error) {
	if ttl <= 0 {
		return defaultTTL, nil
	}
	if ttl > maxTTL {
		return 0, apperr.Invalid("слишком большой срок действия")
	}
	return ttl, nil
}

// CreateManual создаёт именное приглашение на конкретный email. Если
// пользователь с таким email уже зарегистрирован — приглашение сразу же
// погашается и создаётся энролл, ждать отдельного redeem не нужно. Если
// нет — приглашение остаётся висеть pending и будет погашено автоматически
// при регистрации этого email (см. RedeemPendingForEmail).
func (s *Service) CreateManual(ctx context.Context, courseID, invitedByUserID int64, email string, ttl time.Duration) (*invitesdomain.Invite, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, apperr.Invalid("email обязателен")
	}
	ttl, err := resolveTTL(ttl)
	if err != nil {
		return nil, err
	}

	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}

	existingUser, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return nil, err
	}

	inv := invitesdomain.NewInvite(courseID, invitedByUserID, &email, ttl)

	// Повторная отправка той же формы (двойной клик, повтор запроса) —
	// то же приглашение, без второго письма и второго Created.
	var reused *invitesdomain.Invite
	reuse := func(q db.Querier) (bool, error) {
		var err error
		reused, err = s.repo.FindReusableManual(ctx, q, courseID, email, time.Now().Add(-manualRepeatWindow))
		return reused != nil, err
	}

	// Если email уже принадлежит зарегистрированному пользователю —
	// приглашение создаётся и сразу же погашается одной транзакцией (обе
	// записи в core.course_invites и оба события в outbox — вместе).
	// Энролл — вызов чужого Service (enrollment сам управляет своей
	// транзакцией), поэтому делается уже после коммита этой транзакции,
	// не внутри неё.
	if existingUser == nil {
		if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
			if found, err := reuse(q); err != nil || found {
				return err
			}
			if err := s.repo.Save(ctx, q, inv); err != nil {
				return err
			}
			return s.publisher.Publish(ctx, q, invitesdomain.Created{InviteID: inv.ID(), CourseID: inv.CourseID(), InvitedBy: inv.InvitedBy(), Email: inv.Email(), Token: inv.Token(), CreatedAt: inv.CreatedAt()})
		}); err != nil {
			return nil, err
		}
		if reused != nil {
			return reused, nil
		}
		return inv, nil
	}

	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if found, err := reuse(q); err != nil || found {
			return err
		}
		if err := s.repo.Save(ctx, q, inv); err != nil {
			return err
		}
		if err := s.publisher.Publish(ctx, q, invitesdomain.Created{InviteID: inv.ID(), CourseID: inv.CourseID(), InvitedBy: inv.InvitedBy(), Email: inv.Email(), Token: inv.Token(), CreatedAt: inv.CreatedAt()}); err != nil {
			return err
		}

		// Пользователь уже есть — приглашение можно погасить сразу, без
		// ожидания отдельного вызова Redeem по ссылке/токену.
		inv.MarkRedeemed(existingUser.ID)
		if err := s.repo.Save(ctx, q, inv); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, invitesdomain.Redeemed{InviteID: inv.ID(), CourseID: inv.CourseID(), UserID: existingUser.ID, RedeemedAt: *inv.RedeemedAt()})
	}); err != nil {
		return nil, err
	}

	if err := s.enrollments.Enroll(ctx, existingUser.ID, courseID); err != nil {
		return nil, err
	}
	if reused != nil {
		return reused, nil
	}
	return inv, nil
}

// CreateLink создаёт ссылочное приглашение — без привязки к email,
// погашает его тот, кто первым перейдёт по ссылке (см. Redeem).
func (s *Service) CreateLink(ctx context.Context, courseID, invitedByUserID int64, ttl time.Duration) (*invitesdomain.Invite, error) {
	ttl, err := resolveTTL(ttl)
	if err != nil {
		return nil, err
	}

	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}

	inv := invitesdomain.NewInvite(courseID, invitedByUserID, nil, ttl)
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, inv); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, invitesdomain.Created{InviteID: inv.ID(), CourseID: inv.CourseID(), InvitedBy: inv.InvitedBy(), Email: inv.Email(), Token: inv.Token(), CreatedAt: inv.CreatedAt()})
	}); err != nil {
		return nil, err
	}
	return inv, nil
}

// maxLinkUses — верхняя граница лимита записей по многоразовой ссылке.
const maxLinkUses = 10000

// CreateReusableLink создаёт многоразовую ссылку на курс: по ней
// записываются многие, пока не истёк срок и не исчерпан maxUses (nil — без
// лимита). Отзывается как любое приглашение.
func (s *Service) CreateReusableLink(ctx context.Context, courseID, invitedByUserID int64, ttl time.Duration, maxUses *int) (*invitesdomain.Invite, error) {
	ttl, err := resolveTTL(ttl)
	if err != nil {
		return nil, err
	}
	if maxUses != nil && (*maxUses < 1 || *maxUses > maxLinkUses) {
		return nil, apperr.Invalid("лимит записей — от 1 до 10000")
	}
	if _, err := s.courses.Get(ctx, courseID); err != nil {
		return nil, err
	}
	inv := invitesdomain.NewReusableLink(courseID, invitedByUserID, ttl, maxUses)
	if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, inv); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, invitesdomain.Created{InviteID: inv.ID(), CourseID: inv.CourseID(), InvitedBy: inv.InvitedBy(), Email: inv.Email(), Token: inv.Token(), CreatedAt: inv.CreatedAt()})
	}); err != nil {
		return nil, err
	}
	return inv, nil
}

// redeemReusable — вход по многоразовой ссылке: срок проверяется, лимит
// занимается атомарно, повтор того же человека — успех без второй записи.
func (s *Service) redeemReusable(ctx context.Context, inv *invitesdomain.Invite, userID int64) (*invitesdomain.Invite, error) {
	if time.Now().After(inv.ExpiresAt()) {
		return nil, apperr.Conflict("срок действия ссылки истёк")
	}
	err := s.tx.WithinTx(ctx, func(q db.Querier) error {
		added, err := s.repo.RecordUse(ctx, q, inv.ID(), userID)
		if err != nil || !added {
			return err
		}
		return s.publisher.Publish(ctx, q, invitesdomain.Redeemed{InviteID: inv.ID(), CourseID: inv.CourseID(), UserID: userID, RedeemedAt: time.Now()})
	})
	if errors.Is(err, invitesport.ErrInviteExhausted) {
		return nil, apperr.Conflict(err.Error())
	}
	if err != nil {
		return nil, err
	}
	// Энролл идемпотентен: и для новой записи, и для повтора (прошлый запрос
	// мог упасть между учётом и записью на курс).
	if err := s.enrollments.Enroll(ctx, userID, inv.CourseID()); err != nil {
		return nil, err
	}
	return inv, nil
}

// Redeem — погашение приглашения по токену текущим пользователем: и для
// ссылочных приглашений (любой обладатель ссылки), и для именных (если
// пользователь перешёл по ссылке из письма/уведомления сам, не дожидаясь
// автопогашения при регистрации).
func (s *Service) Redeem(ctx context.Context, token string, userID int64) (*invitesdomain.Invite, error) {
	inv, err := s.repo.FindByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if inv == nil {
		return nil, apperr.NotFound("приглашение не найдено")
	}
	if inv.MultiUse() {
		return s.redeemReusable(ctx, inv, userID)
	}
	if inv.RedeemedAt() != nil {
		return s.alreadyRedeemed(ctx, inv, userID)
	}
	if time.Now().After(inv.ExpiresAt()) {
		return nil, apperr.Conflict("срок действия приглашения истёк")
	}

	inv.MarkRedeemed(userID)
	err = s.tx.WithinTx(ctx, func(q db.Querier) error {
		if err := s.repo.Save(ctx, q, inv); err != nil {
			return err
		}
		return s.publisher.Publish(ctx, q, invitesdomain.Redeemed{InviteID: inv.ID(), CourseID: inv.CourseID(), UserID: userID, RedeemedAt: *inv.RedeemedAt()})
	})
	if errors.Is(err, invitesport.ErrInviteRedeemed) {
		// Параллельный запрос погасил приглашение раньше.
		fresh, findErr := s.repo.FindByToken(ctx, token)
		if findErr != nil {
			return nil, findErr
		}
		if fresh == nil {
			return nil, apperr.NotFound("приглашение не найдено")
		}
		return s.alreadyRedeemed(ctx, fresh, userID)
	}
	if err != nil {
		return nil, err
	}
	if err := s.enrollments.Enroll(ctx, userID, inv.CourseID()); err != nil {
		return nil, err
	}
	return inv, nil
}

// alreadyRedeemed — приглашение уже погашено: тем же пользователем —
// повтор (двойной клик, кнопка «назад», повторный переход по ссылке) —
// успех без второго Redeemed, заодно энролл (идемпотентен — на случай, если
// первый запрос упал между погашением и записью на курс); чужим — отказ.
func (s *Service) alreadyRedeemed(ctx context.Context, inv *invitesdomain.Invite, userID int64) (*invitesdomain.Invite, error) {
	if inv.RedeemedBy() == nil || *inv.RedeemedBy() != userID {
		return nil, apperr.Conflict("приглашение уже использовано")
	}
	if err := s.enrollments.Enroll(ctx, userID, inv.CourseID()); err != nil {
		return nil, err
	}
	return inv, nil
}

// RedeemPendingForEmail автоматически гасит все ещё живые именные
// приглашения на этот email — вызывается подпиской на users.UserRegistered
// (см. adapters/in/consumer), когда только что зарегистрировавшийся
// пользователь оказывается тем, кого заранее пригласили по email. Одно
// неудачное погашение не должно останавливать остальные — ошибки
// собираются и возвращаются вместе, через errors.Join.
func (s *Service) RedeemPendingForEmail(ctx context.Context, userID int64, email string) error {
	pending, err := s.repo.FindPendingByEmail(ctx, email)
	if err != nil {
		return err
	}

	var errs []error
	for _, inv := range pending {
		inv.MarkRedeemed(userID)
		if err := s.tx.WithinTx(ctx, func(q db.Querier) error {
			if err := s.repo.Save(ctx, q, inv); err != nil {
				return err
			}
			return s.publisher.Publish(ctx, q, invitesdomain.Redeemed{InviteID: inv.ID(), CourseID: inv.CourseID(), UserID: userID, RedeemedAt: *inv.RedeemedAt()})
		}); err != nil {
			if errors.Is(err, invitesport.ErrInviteRedeemed) {
				continue // погашено параллельно (сам студент перешёл по ссылке)
			}
			errs = append(errs, err)
			continue
		}
		if err := s.enrollments.Enroll(ctx, userID, inv.CourseID()); err != nil {
			errs = append(errs, err)
			continue
		}
	}
	return errors.Join(errs...)
}

// Revoke отзывает ещё не погашенное приглашение.
func (s *Service) Revoke(ctx context.Context, inviteID int64) error {
	err := s.repo.Delete(ctx, inviteID)
	switch {
	case errors.Is(err, invitesport.ErrInviteNotFound):
		return apperr.NotFound(err.Error())
	case errors.Is(err, invitesport.ErrInviteRedeemed):
		return apperr.Conflict(err.Error())
	default:
		return err
	}
}
