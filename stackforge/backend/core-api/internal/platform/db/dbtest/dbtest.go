// Package dbtest — общий вход интеграционных тестов в настоящий Postgres
// (DATABASE_URL или локальный стенд по умолчанию) и сидинг минимальных
// строк, нужных почти каждому такому тесту. Только для _test.go.
package dbtest

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool — пул к тестовой базе; недоступная база пропускает тест (CI роняет
// джобу на любом `--- SKIP`, так что там это видно сразу).
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://stackforge:stackforge@localhost:5432/stackforge?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("нет подключения к Postgres (%v) — пропускаем интеграционный тест", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("Postgres недоступен (%v) — пропускаем интеграционный тест", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

var seq atomic.Int64

// Unique — строка, уникальная в пределах прогона (для email/slug).
func Unique(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), seq.Add(1))
}

// User — студент; удаляется вместе со всем, что на него каскадно ссылается.
func User(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.users (email, password_hash, role) VALUES ($1, 'x', 'student') RETURNING id`,
		Unique("idem-user")+"@example.com").Scan(&id); err != nil {
		t.Fatalf("создание пользователя: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.users WHERE id = $1`, id) })
	return id
}

// Task — миссия додзё (без курса), code_judge.
func Task(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.tasks (slug, title, difficulty, type) VALUES ($1, 'тестовая задача', 'easy', 'code_judge') RETURNING id`,
		Unique("idem-task")).Scan(&id); err != nil {
		t.Fatalf("создание задачи: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.tasks WHERE id = $1`, id) })
	return id
}

// Course — курс code_judge в состоянии live.
func Course(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.courses (slug, title, type, state) VALUES ($1, 'тестовый курс', 'code_judge', 'live') RETURNING id`,
		Unique("idem-course")).Scan(&id); err != nil {
		t.Fatalf("создание курса: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM core.courses WHERE id = $1`, id) })
	return id
}
