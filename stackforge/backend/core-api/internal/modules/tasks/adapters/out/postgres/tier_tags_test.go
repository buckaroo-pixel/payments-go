package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	taskspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/out/postgres"
	taskscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/command"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// Сквозные тесты PATCH /tasks/{id}/tier и PUT /tasks/{id}/tags на уровне
// command.Service + настоящий репозиторий: то, что видит экран админа после
// сохранения, — это то, что вернула база, а не то, что отправила форма.

func integrationPool(t *testing.T) *pgxpool.Pool {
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

func seedTask(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	slug := fmt.Sprintf("tier-tags-%d", time.Now().UnixNano())
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier)
		 VALUES ('code_judge',$1,'тир и теги','описание','easy',71,8) RETURNING id`, slug).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM core.tasks WHERE id = $1`, id) })
	return id
}

func newCommand(pool *pgxpool.Pool) (*taskscommand.Service, *taskspostgres.Repository) {
	repo := taskspostgres.NewRepository(pool)
	return taskscommand.NewService(repo, db.NewTransactor(pool), nil, nil, nil, nil), repo
}

func TestSetTagsNormalizesAndReplaces(t *testing.T) {
	pool := integrationPool(t)
	cmd, repo := newCommand(pool)
	ctx := context.Background()
	id := seedTask(t, pool)

	if err := cmd.SetTags(ctx, id, []string{" Строки ", "#строки", "Сети", ""}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ListTagsByTask(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"сети", "строки"}; !reflect.DeepEqual(got, want) {
		t.Errorf("теги после сохранения = %v, want %v", got, want)
	}

	// Полная замена: пустой набор снимает все теги и читается как [], не nil.
	if err := cmd.SetTags(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	got, err = repo.ListTagsByTask(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("после очистки ожидали пустой не-nil срез, получили %#v", got)
	}
}

func TestSetTagsRejectsInvalidSetUntouched(t *testing.T) {
	pool := integrationPool(t)
	cmd, repo := newCommand(pool)
	ctx := context.Background()
	id := seedTask(t, pool)

	if err := cmd.SetTags(ctx, id, []string{"сети"}); err != nil {
		t.Fatal(err)
	}
	err := cmd.SetTags(ctx, id, []string{"строки", "очень-длинный-тег-который-никак-не-влезает-в-лимит"})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.KindInvalid {
		t.Fatalf("ожидали KindInvalid, получили %v", err)
	}
	got, _ := repo.ListTagsByTask(ctx, id)
	if want := []string{"сети"}; !reflect.DeepEqual(got, want) {
		t.Errorf("отклонённый набор не должен трогать старые теги: %v", got)
	}
}

func TestSetTierSwitchesBetweenKyuAndDan(t *testing.T) {
	pool := integrationPool(t)
	cmd, repo := newCommand(pool)
	ctx := context.Background()
	id := seedTask(t, pool)
	tier := func(v int) *int { return &v }
	before, err := repo.FindTaskByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := cmd.SetTier(ctx, id, nil, tier(2)); err != nil {
		t.Fatal(err)
	}
	task, err := repo.FindTaskByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if task.KyuTier() != nil || task.DanTier() == nil || *task.DanTier() != 2 {
		t.Errorf("после SetTier(дан 2): kyu=%v dan=%v", task.KyuTier(), task.DanTier())
	}
	// Тир — витрина, не содержимое: updated_at (точка отсчёта контрольных
	// прогонов) не должен сдвигаться.
	if !task.UpdatedAt().Equal(before.UpdatedAt()) {
		t.Errorf("SetTier сдвинул updated_at: %v → %v", before.UpdatedAt(), task.UpdatedAt())
	}

	if _, err := cmd.SetTier(ctx, id, tier(3), nil); err != nil {
		t.Fatal(err)
	}
	task, _ = repo.FindTaskByID(ctx, id)
	if task.DanTier() != nil || task.KyuTier() == nil || *task.KyuTier() != 3 {
		t.Errorf("после SetTier(кю 3): kyu=%v dan=%v", task.KyuTier(), task.DanTier())
	}

	if _, err := cmd.SetTier(ctx, id, tier(3), tier(1)); err == nil {
		t.Error("кю и дан одновременно должны отклоняться")
	}
	if _, err := cmd.SetTier(ctx, id, nil, nil); err == nil {
		t.Error("пустой тир должен отклоняться")
	}
}
