// Package postgres — реализация usersport.Repository поверх Postgres.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ usersport.Repository = (*Repository)(nil)

// Save сохраняет агрегат целиком: без id — вставляет новую строку, иначе
// обновляет существующую. Точечных UPDATE снаружи агрегата нет (кроме
// SetPasswordHash — см. ниже, у пароля отдельный узкий путь записи). q —
// обычный *pgxpool.Pool вне транзакции или pgx.Tx, когда сохранение должно
// закоммититься вместе с записью в outbox.
func (r *Repository) Save(ctx context.Context, q db.Querier, u *usersdomain.User) error {
	if u.ID() == 0 {
		const query = `
			INSERT INTO core.users (email, password_hash, role, email_verified, nickname)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, created_at, updated_at`
		var id int64
		var createdAt, updatedAt = u.CreatedAt(), u.UpdatedAt()
		err := q.QueryRow(ctx, query, u.Email(), u.PasswordHash(), u.Role(), u.EmailVerified(), u.Nickname()).
			Scan(&id, &createdAt, &updatedAt)
		if err != nil {
			if uniqueErr := uniqueViolation(err); uniqueErr != nil {
				return uniqueErr
			}
			return fmt.Errorf("создание пользователя %q: %w", u.Email(), err)
		}
		u.MarkPersisted(id, createdAt, updatedAt)
		return nil
	}

	// Обновление пишет только поля профиля. Роль и отметка о подтверждении
	// почты — отдельными узкими записями (SetRole, MarkEmailVerified): иначе
	// правка профиля, загруженного до смены роли админом, вернула бы старую.
	const query = `
		UPDATE core.users
		SET nickname_changed_at = CASE WHEN nickname <> $2 THEN now() ELSE nickname_changed_at END,
		    nickname = $2, first_name = $3, last_name = $4, bio = $5, updated_at = now()
		WHERE id = $1
		RETURNING updated_at, nickname_changed_at`
	var updatedAt = u.UpdatedAt()
	var changedAt *time.Time
	err := q.QueryRow(ctx, query, u.ID(), u.Nickname(), u.FirstName(), u.LastName(), u.Bio()).Scan(&updatedAt, &changedAt)
	if err != nil {
		if uniqueErr := uniqueViolation(err); uniqueErr != nil {
			return uniqueErr
		}
		return fmt.Errorf("обновление пользователя %d: %w", u.ID(), err)
	}
	u.MarkPersisted(u.ID(), u.CreatedAt(), updatedAt)
	u.SetNicknameChangedAt(changedAt)
	return nil
}

// SetPasswordHash — узкий путь записи для восстановления пароля
// (internal/authhttp/http.go): точечный UPDATE, а не перезапись
// всего агрегата через Save — сброс пароля не должен зависеть от того,
// что вызывающий код где-то по пути успел загрузить/не загрузить остальные
// поля профиля.
func (r *Repository) SetPasswordHash(ctx context.Context, userID int64, passwordHash string) error {
	const query = `UPDATE core.users SET password_hash = $2, updated_at = now() WHERE id = $1`
	if _, err := r.pool.Exec(ctx, query, userID, passwordHash); err != nil {
		return fmt.Errorf("обновление пароля пользователя %d: %w", userID, err)
	}
	return nil
}

// Touch — момент логина/рефреша, троттлится прямо в WHERE (не чаще раза в
// 10 минут): без этого условия рефреш-цикл фронта писал бы в БД на каждый
// почти-истёкший токен, а точность до 10 минут "внимания" учителя не нужна.
func (r *Repository) Touch(ctx context.Context, userID int64) error {
	const query = `
		UPDATE core.users
		SET last_seen_at = now()
		WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at < now() - interval '10 minutes')`
	if _, err := r.pool.Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("обновление last_seen_at пользователя %d: %w", userID, err)
	}
	return nil
}

func (r *Repository) FindLastSeenAt(ctx context.Context, userID int64) (*time.Time, error) {
	const query = `SELECT last_seen_at FROM core.users WHERE id = $1`
	var lastSeenAt *time.Time
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&lastSeenAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("получение last_seen_at пользователя %d: %w", userID, err)
	}
	return lastSeenAt, nil
}

func (r *Repository) FindLastSeenAtBatch(ctx context.Context, userIDs []int64) (map[int64]time.Time, error) {
	result := make(map[int64]time.Time, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	const query = `SELECT id, last_seen_at FROM core.users WHERE id = ANY($1) AND last_seen_at IS NOT NULL`
	rows, err := r.pool.Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("получение last_seen_at пользователей: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var seen time.Time
		if err := rows.Scan(&id, &seen); err != nil {
			return nil, fmt.Errorf("чтение last_seen_at: %w", err)
		}
		result[id] = seen
	}
	return result, rows.Err()
}

// SetAvatar — узкая запись аватара (код уже проверен по каталогу, см.
// command.SetAvatar): аватар не влияет ни на один инвариант User.
func (r *Repository) SetAvatar(ctx context.Context, userID int64, code string) error {
	const query = `UPDATE core.users SET avatar = $2 WHERE id = $1`
	if _, err := r.pool.Exec(ctx, query, userID, code); err != nil {
		return fmt.Errorf("обновление аватара пользователя %d: %w", userID, err)
	}
	return nil
}

// FindAvatar — сохранённый код аватара; "" — не выбирал. found=false —
// пользователя нет.
func (r *Repository) FindAvatar(ctx context.Context, userID int64) (string, bool, error) {
	const query = `SELECT coalesce(avatar, '') FROM core.users WHERE id = $1`
	var code string
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&code); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("получение аватара пользователя %d: %w", userID, err)
	}
	return code, true, nil
}

// SetRole — узкая запись роли (см. Save).
func (r *Repository) SetRole(ctx context.Context, q db.Querier, userID int64, role string) error {
	if _, err := q.Exec(ctx, `UPDATE core.users SET role = $2, updated_at = now() WHERE id = $1`, userID, role); err != nil {
		return fmt.Errorf("смена роли пользователя %d: %w", userID, err)
	}
	return nil
}

// SetBlocked — узкая запись блокировки (nil at — снять), см. Save.
func (r *Repository) SetBlocked(ctx context.Context, q db.Querier, userID int64, at *time.Time, reason string) error {
	if _, err := q.Exec(ctx, `UPDATE core.users SET blocked_at = $2, blocked_reason = $3, updated_at = now() WHERE id = $1`, userID, at, reason); err != nil {
		return fmt.Errorf("блокировка пользователя %d: %w", userID, err)
	}
	return nil
}

// MarkEmailVerified — узкая запись отметки о подтверждённой почте (см. Save).
func (r *Repository) MarkEmailVerified(ctx context.Context, q db.Querier, userID int64) error {
	if _, err := q.Exec(ctx, `UPDATE core.users SET email_verified = true, updated_at = now() WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("подтверждение почты пользователя %d: %w", userID, err)
	}
	return nil
}

// SetEmail — узкая запись почты после подтверждения смены (см. Save): почта
// подтверждена по определению — ссылка пришла на неё.
func (r *Repository) SetEmail(ctx context.Context, q db.Querier, userID int64, email string) error {
	if _, err := q.Exec(ctx, `UPDATE core.users SET email = $2, email_verified = true, updated_at = now() WHERE id = $1`, userID, email); err != nil {
		if uniqueErr := uniqueViolation(err); uniqueErr != nil {
			return uniqueErr
		}
		return fmt.Errorf("смена почты пользователя %d: %w", userID, err)
	}
	return nil
}

// Delete — удаление пользователя; каскады и SET NULL описаны в миграциях
// (последний — 60). FK без каскада (потоки, которыми он владеет) возвращают
// ErrHasDependents.
func (r *Repository) Delete(ctx context.Context, q db.Querier, userID int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM core.users WHERE id = $1`, userID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return usersport.ErrHasDependents
		}
		return fmt.Errorf("удаление пользователя %d: %w", userID, err)
	}
	return nil
}

func (r *Repository) CountByRole(ctx context.Context, role string) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.users WHERE role = $1`, role).Scan(&n); err != nil {
		return 0, fmt.Errorf("подсчёт пользователей с ролью %s: %w", role, err)
	}
	return n, nil
}

// uniqueViolation переводит нарушение уникальности email/ника в ошибки
// порта; для остальных ошибок — nil.
func uniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "users_email_key":
		return usersport.ErrEmailExists
	case "users_nickname_lower_key":
		return usersport.ErrNicknameExists
	}
	return nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*usersdomain.User, error) {
	const query = `
		SELECT id, email, password_hash, role, email_verified, nickname, first_name, last_name, bio, created_at, updated_at, nickname_changed_at, blocked_at, blocked_reason
		FROM core.users
		WHERE id = $1`
	return r.scanOne(ctx, query, id)
}

func (r *Repository) FindByEmail(ctx context.Context, email string) (*usersdomain.User, error) {
	const query = `
		SELECT id, email, password_hash, role, email_verified, nickname, first_name, last_name, bio, created_at, updated_at, nickname_changed_at, blocked_at, blocked_reason
		FROM core.users
		WHERE email = $1`
	return r.scanOne(ctx, query, email)
}

// FindByNickname — вход по нику: без учёта регистра, тем же выражением,
// что и уникальный индекс users_nickname_lower_key.
func (r *Repository) FindByNickname(ctx context.Context, nickname string) (*usersdomain.User, error) {
	const query = `
		SELECT id, email, password_hash, role, email_verified, nickname, first_name, last_name, bio, created_at, updated_at, nickname_changed_at, blocked_at, blocked_reason
		FROM core.users
		WHERE lower(nickname) = lower($1)`
	return r.scanOne(ctx, query, nickname)
}

// FindByIDs — батч вместо N обращений: единственный публичный потребитель —
// лидерборд (ники сразу всех строк страницы), см. platform/httpserver.
// Тихо пропускает несуществующие id — тот же приём, что и у tasks.GetMany.
func (r *Repository) FindByIDs(ctx context.Context, ids []int64) ([]*usersdomain.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	const query = `
		SELECT id, email, password_hash, role, email_verified, nickname, first_name, last_name, bio, created_at, updated_at, nickname_changed_at, blocked_at, blocked_reason
		FROM core.users
		WHERE id = ANY($1)`
	rows, err := r.pool.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("список пользователей по id: %w", err)
	}
	defer rows.Close()

	var list []*usersdomain.User
	for rows.Next() {
		var id int64
		var email, passwordHash, role, nickname, firstName, lastName, bio string
		var emailVerified bool
		var createdAt, updatedAt time.Time
		var changedAt, blockedAt *time.Time
		var blockedReason string
		if err := rows.Scan(&id, &email, &passwordHash, &role, &emailVerified, &nickname, &firstName, &lastName, &bio, &createdAt, &updatedAt, &changedAt, &blockedAt, &blockedReason); err != nil {
			return nil, fmt.Errorf("чтение пользователя: %w", err)
		}
		u := usersdomain.Hydrate(id, email, passwordHash, emailVerified, role, nickname, firstName, lastName, bio, createdAt, updatedAt)
		u.SetNicknameChangedAt(changedAt)
		u.SetBlocked(blockedAt, blockedReason)
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *Repository) scanOne(ctx context.Context, query string, arg any) (*usersdomain.User, error) {
	var id int64
	var email, passwordHash, role, nickname, firstName, lastName, bio string
	var emailVerified bool
	var createdAt, updatedAt time.Time
	var changedAt, blockedAt *time.Time
	var blockedReason string
	err := r.pool.QueryRow(ctx, query, arg).Scan(
		&id, &email, &passwordHash, &role, &emailVerified, &nickname, &firstName, &lastName, &bio, &createdAt, &updatedAt, &changedAt, &blockedAt, &blockedReason,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("получение пользователя: %w", err)
	}
	u := usersdomain.Hydrate(id, email, passwordHash, emailVerified, role, nickname, firstName, lastName, bio, createdAt, updatedAt)
	u.SetNicknameChangedAt(changedAt)
	u.SetBlocked(blockedAt, blockedReason)
	return u, nil
}
