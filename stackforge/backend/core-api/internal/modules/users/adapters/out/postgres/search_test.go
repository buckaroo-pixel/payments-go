package postgres

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

// Search находит по префиксу email или ника без учёта регистра, фильтрует
// по роли, уважает limit и не трактует "%"/"_" из запроса как шаблон.
func TestSearch(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	r := NewRepository(pool)
	tag := time.Now().UnixNano() % 1_000_000_000
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.users WHERE email LIKE $1`, fmt.Sprintf("%%_%d@search.test", tag))
	})

	mk := func(prefix, role, nick string) *usersdomain.User {
		u, err := usersdomain.NewUser(fmt.Sprintf("%s_%d@search.test", prefix, tag), "x", role, nick)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Save(ctx, pool, u); err != nil {
			t.Fatalf("сохранение %s: %v", prefix, err)
		}
		return u
	}
	teacher := mk("srchteach", usersdomain.RoleTeacher, fmt.Sprintf("Srch%dT", tag))
	studentA := mk("srchstuda", usersdomain.RoleStudent, fmt.Sprintf("Srch%dA", tag))
	studentB := mk("srchstudb", usersdomain.RoleStudent, fmt.Sprintf("Srch%dB", tag))

	ids := func(list []*usersdomain.User) []int64 {
		out := make([]int64, len(list))
		for i, u := range list {
			out[i] = u.ID()
		}
		return out
	}

	// Пикер преподавателя: только по нику — префикс email не находит никого,
	// а фильтр по роли оставляет одних студентов.
	byEmail, err := r.SearchByNickname(ctx, fmt.Sprintf("srchstuda_%d", tag), usersdomain.RoleStudent, 20)
	if err != nil || len(byEmail) != 0 {
		t.Fatalf("SearchByNickname по префиксу email: %v, err=%v — ожидали пусто", ids(byEmail), err)
	}
	byNick, err := r.SearchByNickname(ctx, fmt.Sprintf("srch%d", tag), usersdomain.RoleStudent, 20)
	if err != nil || len(byNick) != 2 || byNick[0].ID() != studentA.ID() || byNick[1].ID() != studentB.ID() {
		t.Fatalf("SearchByNickname по нику: %v, err=%v — ожидали двух студентов", ids(byNick), err)
	}

	// По префиксу ника, без учёта регистра, упорядочено по нику.
	got, err := r.Search(ctx, strings.ToLower(fmt.Sprintf("SRCH%d", tag)), "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{studentA.ID(), studentB.ID(), teacher.ID()}; fmt.Sprint(ids(got)) != fmt.Sprint(want) {
		t.Fatalf("поиск по нику = %v, ожидали %v", ids(got), want)
	}

	// Фильтр по роли.
	got, err = r.Search(ctx, fmt.Sprintf("srch%d", tag), usersdomain.RoleTeacher, 20)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ids(got)) != fmt.Sprint([]int64{teacher.ID()}) {
		t.Fatalf("фильтр role=teacher = %v, ожидали только %d", ids(got), teacher.ID())
	}

	// По префиксу email, без учёта регистра.
	got, err = r.Search(ctx, fmt.Sprintf("SRCHSTUDB_%d", tag), "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ids(got)) != fmt.Sprint([]int64{studentB.ID()}) {
		t.Fatalf("поиск по email = %v, ожидали только %d", ids(got), studentB.ID())
	}

	// "_" ищется буквально: как шаблон LIKE "srchstud__<tag>" нашёл бы обоих студентов.
	got, err = r.Search(ctx, fmt.Sprintf("srchstud__%d", tag), "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("'_' в запросе сработал как шаблон LIKE: %v", ids(got))
	}

	// Limit.
	got, err = r.Search(ctx, fmt.Sprintf("srch%d", tag), "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("limit=2, получили %d", len(got))
	}

	// "%" ищется буквально — пустой срез, не nil.
	got, err = r.Search(ctx, fmt.Sprintf("srch%d%%", tag), "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("'%%' в запросе: ожидали пустой не-nil срез, получили %v", ids(got))
	}
}
