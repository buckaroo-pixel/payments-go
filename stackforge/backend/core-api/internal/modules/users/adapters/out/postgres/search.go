package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

// likeEscaper экранирует спецсимволы LIKE: введённые "%" и "_" ищутся как
// обычные символы, а не как шаблон.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Search — префиксный поиск по email или нику без учёта регистра, с
// необязательным фильтром по роли. Пустой q — первые limit пользователей
// (роли) по нику: пикер владельца потока открывается уже со списком
// преподавателей, не с пустым полем. Масштаб — пикеры админки, не каталог:
// отдельного индекса под префикс не заводим.
func (r *Repository) Search(ctx context.Context, q, role string, limit int) ([]*usersdomain.User, error) {
	const query = `
		SELECT id, email, password_hash, role, email_verified, nickname, first_name, last_name, bio, created_at, updated_at
		FROM core.users
		WHERE ($1 = '' OR lower(email) LIKE $1 || '%' ESCAPE '\' OR lower(nickname) LIKE $1 || '%' ESCAPE '\')
		  AND ($2 = '' OR role = $2)
		ORDER BY lower(nickname), id
		LIMIT $3`
	return r.search(ctx, query, q, role, limit)
}

// SearchByNickname — тот же поиск, но только по нику: для преподавателя,
// которому нельзя по префиксу email подбирать чужие адреса.
func (r *Repository) SearchByNickname(ctx context.Context, q, role string, limit int) ([]*usersdomain.User, error) {
	const query = `
		SELECT id, email, password_hash, role, email_verified, nickname, first_name, last_name, bio, created_at, updated_at
		FROM core.users
		WHERE ($1 = '' OR lower(nickname) LIKE $1 || '%' ESCAPE '\')
		  AND ($2 = '' OR role = $2)
		ORDER BY lower(nickname), id
		LIMIT $3`
	return r.search(ctx, query, q, role, limit)
}

func (r *Repository) search(ctx context.Context, query, q, role string, limit int) ([]*usersdomain.User, error) {
	prefix := likeEscaper.Replace(strings.ToLower(q))
	rows, err := r.pool.Query(ctx, query, prefix, role, limit)
	if err != nil {
		return nil, fmt.Errorf("поиск пользователей %q: %w", q, err)
	}
	defer rows.Close()

	list := make([]*usersdomain.User, 0, limit)
	for rows.Next() {
		var id int64
		var email, passwordHash, userRole, nickname, firstName, lastName, bio string
		var emailVerified bool
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&id, &email, &passwordHash, &userRole, &emailVerified, &nickname, &firstName, &lastName, &bio, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("чтение найденного пользователя: %w", err)
		}
		list = append(list, usersdomain.Hydrate(id, email, passwordHash, emailVerified, userRole, nickname, firstName, lastName, bio, createdAt, updatedAt))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("поиск пользователей %q: %w", q, err)
	}
	return list, nil
}
