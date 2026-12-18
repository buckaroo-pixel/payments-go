// Package query — операции notifications, которые только читают:
// ListByUser/CountUnread.
package query

import (
	"context"

	notificationsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/application/port"
	notificationsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/domain"
)

type Service struct {
	repo    notificationsport.Repository
	signals notificationsport.Signaler
}

func NewService(repo notificationsport.Repository, signals notificationsport.Signaler) *Service {
	return &Service{repo: repo, signals: signals}
}

// Watch — сигналы «список изменился» для потока в браузер (см. Signaler).
func (s *Service) Watch(userID int64) (<-chan struct{}, func()) {
	return s.signals.Subscribe(userID)
}

func (s *Service) ListByUser(ctx context.Context, userID int64, limit int, cursor int64) ([]*notificationsdomain.Notification, int, error) {
	return s.repo.ListByUser(ctx, userID, limit, cursor)
}

func (s *Service) CountUnread(ctx context.Context, userID int64) (int, error) {
	return s.repo.CountUnread(ctx, userID)
}

// SettingItem — категория уведомлений с каналами пользователя на экране настроек.
type SettingItem struct {
	Category    notificationsdomain.Category
	Title       string
	Description string
	Channels    notificationsdomain.Channels
}

// Settings — настройки уведомлений пользователя: все категории в порядке экрана,
// у несохранённых — значения по умолчанию.
func (s *Service) Settings(ctx context.Context, userID int64) ([]SettingItem, error) {
	prefs, err := s.repo.ListPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	cats := notificationsdomain.Categories()
	out := make([]SettingItem, len(cats))
	for i, c := range cats {
		ch := c.Default
		if p, ok := prefs[c.Category]; ok {
			ch = p
		}
		out[i] = SettingItem{Category: c.Category, Title: c.Title, Description: c.Description, Channels: ch}
	}
	return out, nil
}

// EmailSettings — режим почты и пояс пользователя (по умолчанию — «сразу», Москва).
func (s *Service) EmailSettings(ctx context.Context, userID int64) (notificationsdomain.EmailSettings, error) {
	m, err := s.repo.EmailSettingsFor(ctx, []int64{userID})
	if err != nil {
		return notificationsdomain.EmailSettings{}, err
	}
	if st, ok := m[userID]; ok {
		return st, nil
	}
	return notificationsdomain.DefaultEmailSettings(), nil
}
