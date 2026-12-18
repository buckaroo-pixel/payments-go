package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	usersport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/port"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

// ListAdmin — страница пользователей для админа. Поиск — подстрока по нику,
// почте, имени и фамилии (масштаб — тысячи пользователей, отдельный индекс не
// нужен); порядок — только из белого списка, в SQL значения не подставляются.
func (r *Repository) ListAdmin(ctx context.Context, f usersport.AdminFilter) ([]usersdomain.AdminItem, int, error) {
	order := "created_at DESC, id DESC"
	switch f.Sort {
	case usersport.SortNickname:
		order = "lower(nickname), id"
	case usersport.SortLastSeen:
		order = "last_seen_at DESC NULLS LAST, id DESC"
	}
	const where = `
		($1 = '' OR strpos(lower(nickname), $1) > 0 OR strpos(lower(email), $1) > 0
		   OR strpos(lower(first_name || ' ' || last_name), $1) > 0)
		AND ($2 = '' OR role = $2)
		AND ($3 = ''
		     OR ($3 = 'blocked' AND blocked_at IS NOT NULL)
		     OR ($3 = 'unverified' AND NOT email_verified)
		     OR ($3 = 'inactive' AND (last_seen_at IS NULL OR last_seen_at < now() - interval '30 days')))`
	q := strings.ToLower(strings.TrimSpace(f.Q))

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.users WHERE `+where, q, f.Role, f.Status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт пользователей: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, email, password_hash, role, email_verified, nickname, first_name, last_name, bio,
		       created_at, updated_at, nickname_changed_at, blocked_at, blocked_reason, last_seen_at
		FROM core.users WHERE `+where+`
		ORDER BY `+order+`
		LIMIT $4 OFFSET $5`, q, f.Role, f.Status, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("список пользователей: %w", err)
	}
	defer rows.Close()

	items := make([]usersdomain.AdminItem, 0, f.Limit)
	for rows.Next() {
		var id int64
		var email, hash, role, nick, first, last, bio, reason string
		var verified bool
		var created, updated time.Time
		var changedAt, blockedAt, seen *time.Time
		if err := rows.Scan(&id, &email, &hash, &role, &verified, &nick, &first, &last, &bio,
			&created, &updated, &changedAt, &blockedAt, &reason, &seen); err != nil {
			return nil, 0, fmt.Errorf("чтение пользователя: %w", err)
		}
		u := usersdomain.Hydrate(id, email, hash, verified, role, nick, first, last, bio, created, updated)
		u.SetNicknameChangedAt(changedAt)
		u.SetBlocked(blockedAt, reason)
		items = append(items, usersdomain.AdminItem{User: u, LastSeenAt: seen})
	}
	return items, total, rows.Err()
}
