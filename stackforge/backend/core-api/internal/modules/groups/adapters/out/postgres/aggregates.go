package postgres

import (
	"context"
	"fmt"

	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
)

// ListAllNewestPage — keyset-страница всех потоков (см. internal/pagination):
// id DESC, курсор — id последнего потока прошлой страницы.
func (r *Repository) ListAllNewestPage(ctx context.Context, limit int, cursor int64) ([]*groupsdomain.Group, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM core.groups`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("подсчёт потоков: %w", err)
	}
	const query = `
		SELECT id, name, institution, term, course_id, owner_id, created_at
		FROM core.groups
		WHERE ($2::bigint = 0 OR id < $2)
		ORDER BY id DESC
		LIMIT $1`
	list, err := r.list(ctx, query, limit, cursor)
	return list, total, err
}

func (r *Repository) CountInstitutions(ctx context.Context) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(DISTINCT institution) FROM core.groups`).Scan(&n); err != nil {
		return 0, fmt.Errorf("подсчёт вузов: %w", err)
	}
	return n, nil
}

func (r *Repository) ListMemberIDsByGroups(ctx context.Context, groupIDs []int64) (map[int64][]int64, error) {
	result := make(map[int64][]int64, len(groupIDs))
	if len(groupIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT group_id, user_id FROM core.group_members
		WHERE group_id = ANY($1)
		ORDER BY group_id, added_at`
	rows, err := r.pool.Query(ctx, query, groupIDs)
	if err != nil {
		return nil, fmt.Errorf("участники потоков: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var groupID, userID int64
		if err := rows.Scan(&groupID, &userID); err != nil {
			return nil, fmt.Errorf("чтение участника потока: %w", err)
		}
		result[groupID] = append(result[groupID], userID)
	}
	return result, rows.Err()
}
