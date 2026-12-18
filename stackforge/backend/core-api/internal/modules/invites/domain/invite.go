// Package domain — агрегат Invite: приглашение на курс. Энролл теперь
// закрыт для самозаписи — попасть на курс можно только погасив
// приглашение: либо именное (на конкретный email, преподаватель/админ
// создаёт вручную), либо ссылку (без email, достаётся тому, кто первым
// перейдёт по ней).
package domain

import "time"

// Invite — агрегат. Поля приватные, менять — только через методы.
type Invite struct {
	id         int64
	courseID   int64
	invitedBy  int64
	email      *string
	token      string
	expiresAt  time.Time
	redeemedAt *time.Time
	redeemedBy *int64
	createdAt  time.Time

	// Многоразовая ссылка: по ней записываются многие, пока не истёк срок и
	// не исчерпан лимит (maxUses nil — без лимита). redeemedAt у неё не ставится.
	multiUse  bool
	maxUses   *int
	usesCount int
}

// NewInvite создаёт именное (email != nil) либо ссылочное (email == nil)
// приглашение. Токен генерирует БД (DEFAULT gen_random_uuid()) — здесь
// намеренно не заполняется, чтобы единственным источником истины для него
// оставалась миграция 000018.
func NewInvite(courseID, invitedBy int64, email *string, ttl time.Duration) *Invite {
	return &Invite{
		courseID:  courseID,
		invitedBy: invitedBy,
		email:     email,
		expiresAt: time.Now().Add(ttl),
	}
}

// NewReusableLink — многоразовая ссылка на курс: без email, по ней
// записывается любой, пока не истёк срок и не исчерпан maxUses (nil — без
// лимита).
func NewReusableLink(courseID, invitedBy int64, ttl time.Duration, maxUses *int) *Invite {
	i := NewInvite(courseID, invitedBy, nil, ttl)
	i.multiUse, i.maxUses = true, maxUses
	return i
}

// HydrateUsage — состояние многоразовой ссылки из БД, отдельно от основных полей.
func (i *Invite) HydrateUsage(multiUse bool, maxUses *int, usesCount int) {
	i.multiUse, i.maxUses, i.usesCount = multiUse, maxUses, usesCount
}

func (i *Invite) MultiUse() bool { return i.multiUse }
func (i *Invite) MaxUses() *int  { return i.maxUses }
func (i *Invite) UsesCount() int { return i.usesCount }

// Exhausted — у многоразовой ссылки закончился лимит записей.
func (i *Invite) Exhausted() bool {
	return i.multiUse && i.maxUses != nil && i.usesCount >= *i.maxUses
}

// Hydrate реконструирует Invite из уже персистентного состояния
// (SELECT-путь адаптера).
func Hydrate(id, courseID, invitedBy int64, email *string, token string, expiresAt time.Time, redeemedAt *time.Time, redeemedBy *int64, createdAt time.Time) *Invite {
	return &Invite{
		id: id, courseID: courseID, invitedBy: invitedBy, email: email, token: token,
		expiresAt: expiresAt, redeemedAt: redeemedAt, redeemedBy: redeemedBy, createdAt: createdAt,
	}
}

// MarkPersisted — заносит id/token/expiresAt/createdAt, сгенерированные БД
// при INSERT. Вызывается только на создании — при погашении (UPDATE)
// ничего DB-generated не меняется, кроме уже выставленных здесь же
// redeemed_at/redeemed_by.
func (i *Invite) MarkPersisted(id int64, token string, expiresAt, createdAt time.Time) {
	i.id = id
	i.token = token
	i.expiresAt = expiresAt
	i.createdAt = createdAt
}

// MarkRedeemed — единственный способ погасить приглашение.
func (i *Invite) MarkRedeemed(userID int64) {
	now := time.Now()
	i.redeemedAt = &now
	i.redeemedBy = &userID
}

func (i *Invite) ID() int64              { return i.id }
func (i *Invite) CourseID() int64        { return i.courseID }
func (i *Invite) InvitedBy() int64       { return i.invitedBy }
func (i *Invite) Email() *string         { return i.email }
func (i *Invite) Token() string          { return i.token }
func (i *Invite) ExpiresAt() time.Time   { return i.expiresAt }
func (i *Invite) RedeemedAt() *time.Time { return i.redeemedAt }
func (i *Invite) RedeemedBy() *int64     { return i.redeemedBy }
func (i *Invite) CreatedAt() time.Time   { return i.createdAt }

// Created — публикуется при создании приглашения (именного или
// ссылочного). Email нет для ссылочных приглашений. Token — тот же
// одноразовый секрет, что и в самой таблице core.course_invites — событие
// для именных приглашений потребляет invites' consumer (письмо со ссылкой
// на редим); хранить токен здесь не более чувствительно, чем то, что он
// уже лежит в Postgres открытым текстом.
type Created struct {
	InviteID  int64
	CourseID  int64
	InvitedBy int64
	Email     *string
	Token     string
	CreatedAt time.Time
}

func (Created) Name() string { return "invites.Created" }

// Redeemed — публикуется при погашении приглашения (по токену/ссылке,
// вручную существующему пользователю, либо автоматически при регистрации
// приглашённого email).
type Redeemed struct {
	InviteID   int64
	CourseID   int64
	UserID     int64
	RedeemedAt time.Time
}

func (Redeemed) Name() string { return "invites.Redeemed" }
