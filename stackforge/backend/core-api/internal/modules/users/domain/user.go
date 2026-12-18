// Package domain — агрегат User. Ключ идентичности — собственный id, пароль
// хранится bcrypt-хешем, роль — прямо в этой таблице (свой auth, без
// внешнего IdP).
package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// bcryptCost — стандартный дефолт библиотеки (10) специально не берём как
// "он и так есть": 12 держит время хеширования в разумных ~100мс на
// современном железе, оставаясь ощутимо дороже перебора, чем дефолт.
const bcryptCost = 12

// Role — три роли платформы. Отдельного типа-перечисления в БД нет —
// простая проверка CHECK на уровне миграции.
const (
	RoleStudent = "student"
	RoleTeacher = "teacher"
	RoleAdmin   = "admin"
)

// User — агрегат. Поля приватные, менять — только через методы.
type User struct {
	id           int64
	email        string
	passwordHash string
	// emailVerified — почта подтверждена по ссылке из письма
	// (MarkEmailVerified). Ни один сценарий не блокируется неподтверждённой
	// почтой: SMTP может быть не настроен, иначе заперли бы всех.
	emailVerified bool
	role          string
	// nickname — публичный хэндл и второй логин (уникален без учёта
	// регистра); firstName/lastName — только отображаемые поля, дубли
	// между разными пользователями допустимы.
	nickname  string
	firstName string
	lastName  string
	// bio — «о себе» на публичном профиле (см. SetBio), пустая строка — нет.
	bio string
	// nicknameChangedAt — когда ник меняли в последний раз (nil — ни разу,
	// первая смена свободна); см. NicknameChangeableAt.
	nicknameChangedAt *time.Time
	// blockedAt — аккаунт заблокирован администратором (nil — нет); причина
	// видна админу и самому пользователю при попытке входа.
	blockedAt     *time.Time
	blockedReason string
	createdAt     time.Time
	updatedAt     time.Time
}

// HashPassword — bcrypt-хеш пароля для передачи в command.Service.Create/
// SetPassword. Отдельная функция пакета, а не метод агрегата — хешировать
// нужно и до появления самого User (регистрация), и после (сброс пароля).
func HashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// NewUser создаёт нового пользователя (см. command.Service.Create). Пустой
// nickname — сгенерировать из email (DefaultNickname); свой проверяется
// правилом ValidateNickname. Уникальность обеспечивает БД (индекс по
// lower(nickname)), подбор свободного — command.Service.Create.
func NewUser(email, passwordHash, role, nickname string) (*User, error) {
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		nickname = DefaultNickname(email)
	} else if err := ValidateNickname(nickname); err != nil {
		return nil, err
	}
	return &User{
		email:        email,
		passwordHash: passwordHash,
		role:         role,
		nickname:     nickname,
	}, nil
}

// Hydrate реконструирует User из уже персистентного состояния (SELECT-путь
// адаптера) — не проверяет инварианты повторно, доверяет БД.
func Hydrate(id int64, email, passwordHash string, emailVerified bool, role, nickname, firstName, lastName, bio string, createdAt, updatedAt time.Time) *User {
	return &User{
		id: id, email: email, passwordHash: passwordHash, emailVerified: emailVerified,
		role: role, nickname: nickname, firstName: firstName, lastName: lastName, bio: bio,
		createdAt: createdAt, updatedAt: updatedAt,
	}
}

// MarkPersisted — единственный экспортированный мутатор, которым адаптер
// вправе трогать агрегат снаружи пакета: заносит id/таймстемпы, сгенерированные
// БД при INSERT/UPDATE ... RETURNING.
func (u *User) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	u.id = id
	u.createdAt = createdAt
	u.updatedAt = updatedAt
}

// nicknameRe — ник служит вторым логином (см. CLAUDE.md, «Авторизация»):
// буквы любого алфавита, цифры, '_', '.', '-', от 3 до 32 символов. '@' в
// нём быть не может — по нему вход отличает email от ника.
var nicknameRe = regexp.MustCompile(`^[\p{L}\p{N}_.\-]{3,32}$`)

// ValidateNickname — правило формата ника; уникальность проверяет БД.
func ValidateNickname(nickname string) error {
	if !nicknameRe.MatchString(nickname) {
		return apperr.Invalid("никнейм — от 3 до 32 символов: буквы, цифры, «_», «.» и «-»")
	}
	return nil
}

// DefaultNickname — ник нужен сразу (показывается в комментариях/дуэлях/
// лидерборде и годится для входа), поэтому при регистрации без своего ника
// берём локальную часть email без суффиксов-разрядителей. Занятость
// решает command.Service.Create, дописывая NicknameWithSuffix.
func DefaultNickname(email string) string {
	local := email
	if i := strings.IndexByte(email, '@'); i >= 0 {
		local = email[:i]
	}
	local = sanitizeNickname(local)
	if len(local) > 26 {
		local = local[:26]
	}
	if len(local) < 3 {
		return "voin_" + local
	}
	return local
}

// NicknameWithSuffix — вариант ника с числовым суффиксом на случай, если
// base занят; укладывается в 32 символа.
func NicknameWithSuffix(base string, n int) string {
	suffix := "_" + strconv.Itoa(n)
	runes := []rune(base)
	if len(runes)+len(suffix) > 32 {
		runes = runes[:32-len(suffix)]
	}
	return string(runes) + suffix
}

var (
	nickAdjectives = []string{"swift", "quiet", "brave", "lucky", "clever", "calm", "bold", "sharp", "bright", "steady", "wild", "keen", "iron", "silent", "rapid", "noble"}
	nickNouns      = []string{"fox", "ronin", "falcon", "panda", "tiger", "samurai", "ninja", "wolf", "crane", "dragon", "otter", "hawk", "lynx", "badger", "gopher", "kappa"}
)

// RandomNickname — случайный ник вида «swift_fox_482» (прилагательное,
// существительное и число из rnd(n) ∈ [0, n)); всегда проходит ValidateNickname.
// Занятость проверяет вызывающий.
func RandomNickname(rnd func(n int) int) string {
	return nickAdjectives[rnd(len(nickAdjectives))] + "_" + nickNouns[rnd(len(nickNouns))] + "_" + strconv.Itoa(100+rnd(900))
}

// sanitizeNickname оставляет только буквы/цифры/подчёркивание — остальное
// (точки, плюсы и т.д. из email) вырезаем, чтобы ник был опрятным хэндлом.
func sanitizeNickname(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PasswordMatches сверяет обычный пароль с сохранённым bcrypt-хешем.
func (u *User) PasswordMatches(plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(plain)) == nil
}

// NicknameChangeInterval — как часто можно менять ник.
const NicknameChangeInterval = 30 * 24 * time.Hour

// NicknameChangeableAt — момент, с которого ник можно сменить снова; nil —
// можно прямо сейчас (ник ещё не меняли или срок вышел).
func (u *User) NicknameChangeableAt(now time.Time) *time.Time {
	if u.nicknameChangedAt == nil {
		return nil
	}
	next := u.nicknameChangedAt.Add(NicknameChangeInterval)
	if !next.After(now) {
		return nil
	}
	return &next
}

// SetNicknameChangedAt заносит отметку последней смены ника из БД
// (SELECT-путь адаптера и RETURNING после Save).
func (u *User) SetNicknameChangedAt(t *time.Time) { u.nicknameChangedAt = t }

// SetBlocked заносит состояние блокировки из БД (SELECT-путь адаптера).
func (u *User) SetBlocked(at *time.Time, reason string) { u.blockedAt, u.blockedReason = at, reason }

func (u *User) Blocked() bool         { return u.blockedAt != nil }
func (u *User) BlockedAt() *time.Time { return u.blockedAt }
func (u *User) BlockedReason() string { return u.blockedReason }

// MaxBlockReason — длина причины блокировки.
const MaxBlockReason = 200

// Block — блокировка администратором actorID. Нельзя заблокировать себя и
// другого администратора (сначала сменить роль: так права на платформе
// никто не отнимает одним кликом). Повторная блокировка обновляет причину.
func (u *User) Block(actorID int64, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	switch {
	case u.id == actorID:
		return apperr.Invalid("нельзя заблокировать самого себя")
	case u.role == RoleAdmin:
		return apperr.Invalid("нельзя заблокировать администратора — сначала смените роль")
	case utf8.RuneCountInString(reason) > MaxBlockReason:
		return apperr.Invalid("причина длиннее 200 символов")
	}
	if u.blockedAt == nil {
		u.blockedAt = &now
	}
	u.blockedReason = reason
	return nil
}

// Unblock снимает блокировку (повтор — не ошибка).
func (u *User) Unblock() { u.blockedAt, u.blockedReason = nil, "" }

// UpdateProfile — единственный способ сменить поля профиля. Ник — второй
// логин: формат проверяется здесь, уникальность — индексом БД (занятый ник
// репозиторий возвращает как usersport.ErrNicknameExists). Прежний ник, если
// он не проходит нынешнее правило (заведён до него), можно оставить как есть.
// Сменить ник можно раз в NicknameChangeInterval (now — текущий момент).
func (u *User) UpdateProfile(now time.Time, nickname, firstName, lastName string) error {
	nickname = strings.TrimSpace(nickname)
	if nickname != u.nickname {
		if err := ValidateNickname(nickname); err != nil {
			return err
		}
		if next := u.NicknameChangeableAt(now); next != nil {
			return apperr.Conflict(fmt.Sprintf("никнейм можно менять раз в 30 дней — следующая смена %s", next.UTC().Format("02.01.2006")))
		}
		u.nicknameChangedAt = &now
	}
	first, last, err := validateName(firstName, lastName)
	if err != nil {
		return err
	}
	u.nickname = nickname
	u.firstName, u.lastName = first, last
	return nil
}

// maxNameRunes — предел длины имени и фамилии.
const maxNameRunes = 64

// validateName — имя и фамилия обязательны (показываются в сайдбаре, журнале
// и ведомости потока): непустые после обрезки пробелов, не длиннее 64 символов.
func validateName(firstName, lastName string) (first, last string, err error) {
	first, last = strings.TrimSpace(firstName), strings.TrimSpace(lastName)
	if first == "" {
		return "", "", apperr.Invalid("укажите имя")
	}
	if last == "" {
		return "", "", apperr.Invalid("укажите фамилию")
	}
	if utf8.RuneCountInString(first) > maxNameRunes || utf8.RuneCountInString(last) > maxNameRunes {
		return "", "", apperr.Invalid("имя и фамилия — не длиннее 64 символов")
	}
	return first, last, nil
}

// SetName задаёт имя и фамилию при регистрации (дальше они правятся через
// UpdateProfile). Оба поля обязательны.
func (u *User) SetName(firstName, lastName string) error {
	first, last, err := validateName(firstName, lastName)
	if err != nil {
		return err
	}
	u.firstName, u.lastName = first, last
	return nil
}

// MaxBioLength — потолок «о себе» в символах (не байтах); тот же предел
// держит CHECK в миграции 59.
const MaxBioLength = 2000

// SetBio — «о себе» на публичном профиле: Markdown до MaxBioLength символов.
// Переводы строк нормализуются к \n, пробелы и пустые строки по краям
// обрезаются, три и более пустых строк подряд схлопываются в одну (абзацы
// сохраняются). Сырой HTML фронт не рендерит (shared/ui/Markdown).
func (u *User) SetBio(bio string) error {
	bio = strings.ReplaceAll(bio, "\r\n", "\n")
	bio = strings.TrimSpace(bio)
	for strings.Contains(bio, "\n\n\n") {
		bio = strings.ReplaceAll(bio, "\n\n\n", "\n\n")
	}
	if utf8.RuneCountInString(bio) > MaxBioLength {
		return apperr.Invalid(fmt.Sprintf("«о себе» — не длиннее %d символов", MaxBioLength))
	}
	u.bio = bio
	return nil
}

func (u *User) ID() int64     { return u.id }
func (u *User) Email() string { return u.email }

// PasswordHash — нужен только адаптеру хранения при INSERT новой строки;
// сверка пароля идёт через PasswordMatches, а не сравнением хешей снаружи.
func (u *User) PasswordHash() string { return u.passwordHash }
func (u *User) EmailVerified() bool  { return u.emailVerified }
func (u *User) Role() string         { return u.role }
func (u *User) Nickname() string     { return u.nickname }
func (u *User) FirstName() string    { return u.firstName }
func (u *User) LastName() string     { return u.lastName }
func (u *User) Bio() string          { return u.bio }

// NicknameChangedAt — момент последней смены ника (nil — не меняли).
func (u *User) NicknameChangedAt() *time.Time { return u.nicknameChangedAt }
func (u *User) CreatedAt() time.Time          { return u.createdAt }
func (u *User) UpdatedAt() time.Time          { return u.updatedAt }

// DisplayName — то, что реально показываем в UI: полное имя, если оно
// заполнено, иначе ник.
func (u *User) DisplayName() string {
	full := strings.TrimSpace(u.firstName + " " + u.lastName)
	if full != "" {
		return full
	}
	return u.nickname
}

// UserRegistered — публикуется один раз, при регистрации (command.Service.Create).
type UserRegistered struct {
	UserID int64
	Email  string
}

func (UserRegistered) Name() string { return "users.UserRegistered" }

// UserDeleted — публикуется при удалении аккаунта в той же транзакции, что и
// DELETE: подписчики чистят то, что хранится вне Postgres (проекции в Redis).
type UserDeleted struct {
	UserID int64
}

func (UserDeleted) Name() string { return "users.UserDeleted" }

// AdminItem — пользователь в списке админа: сам агрегат и момент последнего
// захода (nil — ни разу). Читается одним запросом, вне агрегата.
type AdminItem struct {
	User       *User
	LastSeenAt *time.Time
}
