// Package domain — агрегат Group: конкретный поток (когорта студентов вуза)
// на конкретном курсе, за которым закреплён один преподаватель (owner).
// Состав участников — не часть агрегата (отдельная таблица
// core.group_members, без верхней границы), поэтому у Group нет своего
// списка участников, только identity и метаданные потока.
package domain

import (
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Group — агрегат. Поля приватные, менять — только через методы.
type Group struct {
	id          int64
	name        string
	institution string
	term        string
	courseID    int64
	ownerID     int64
	createdAt   time.Time
}

func NewGroup(name, institution, term string, courseID, ownerID int64) (*Group, error) {
	if name == "" {
		return nil, apperr.Invalid("name обязателен")
	}
	if institution == "" {
		return nil, apperr.Invalid("institution обязателен")
	}
	if term == "" {
		return nil, apperr.Invalid("term обязателен")
	}
	return &Group{name: name, institution: institution, term: term, courseID: courseID, ownerID: ownerID}, nil
}

// Hydrate реконструирует Group из уже персистентного состояния.
func Hydrate(id int64, name, institution, term string, courseID, ownerID int64, createdAt time.Time) *Group {
	return &Group{
		id: id, name: name, institution: institution, term: term,
		courseID: courseID, ownerID: ownerID, createdAt: createdAt,
	}
}

// MarkPersisted — заносит id/created_at, сгенерированные БД при INSERT.
func (g *Group) MarkPersisted(id int64, createdAt time.Time) {
	g.id = id
	g.createdAt = createdAt
}

// SetOwner — смена преподавателя-владельца потока. Только admin (проверка —
// в application/command, не здесь: домен не знает про роли).
func (g *Group) SetOwner(ownerID int64) {
	g.ownerID = ownerID
}

// IsOwnedBy — владеет ли этим потоком именно этот пользователь. Основа
// авторизации "свои группы" в application-слое.
func (g *Group) IsOwnedBy(userID int64) bool {
	return g.ownerID == userID
}

func (g *Group) ID() int64            { return g.id }
func (g *Group) Name() string         { return g.name }
func (g *Group) Institution() string  { return g.institution }
func (g *Group) Term() string         { return g.term }
func (g *Group) CourseID() int64      { return g.courseID }
func (g *Group) OwnerID() int64       { return g.ownerID }
func (g *Group) CreatedAt() time.Time { return g.createdAt }
