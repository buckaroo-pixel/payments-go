package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://stackforge:stackforge@localhost:5432/stackforge?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("нет подключения к Postgres (%v)", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("Postgres недоступен (%v)", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func seedMission(t *testing.T, pool *pgxpool.Pool, tag, title string, verified bool) {
	t.Helper()
	slug := fmt.Sprintf("srch-%s-%d", tag, time.Now().UnixNano())
	var verifiedAt any
	if verified {
		verifiedAt = time.Now()
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, verified_at)
		 VALUES ('code_judge',$1,$2,'описание','easy',71,8,$3)`, slug, title, verifiedAt); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM core.tasks WHERE slug = $1`, slug) })
}

func TestTaskSearchVerifiedAndExcludedCourses(t *testing.T) {
	pool := testPool(t)
	r := NewRepository(pool)
	ctx := context.Background()
	key := fmt.Sprintf("tsk%d", time.Now().UnixNano()%1_000_000)
	seedMission(t, pool, "v", key+" проверенная", true)
	seedMission(t, pool, "u", key+" непроверенная", false)

	student, err := r.Search(ctx, key, true, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(student) != 1 {
		t.Fatalf("студент видит только проверенную: %d", len(student))
	}
	staff, _ := r.Search(ctx, key, false, []int64{}, 10)
	if len(staff) != 2 {
		t.Errorf("преподаватель видит обе: %d", len(staff))
	}
	// Исключение курсов не задевает миссии (course_id IS NULL).
	excl, _ := r.Search(ctx, key, false, []int64{999999}, 10)
	if len(excl) != 2 {
		t.Errorf("миссии не должны выпадать из-за excludeCourseIDs: %d", len(excl))
	}
}
