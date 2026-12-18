package postgres

import (
	"context"
	"testing"
)

// Токен не в формате UUID — «не найдено» без обращения к базе (раньше
// Postgres падал на приведении типа, и ссылка отдавала 500).
func TestFindByTokenMalformed(t *testing.T) {
	r := &Repository{}
	for _, token := range []string{"bad", "", "123", "not-a-uuid-at-all"} {
		inv, err := r.FindByToken(context.Background(), token)
		if err != nil || inv != nil {
			t.Errorf("FindByToken(%q) = %v, %v; ожидали nil, nil", token, inv, err)
		}
	}
}
