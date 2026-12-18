package postgres

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

// catalogSeed — миссия для тестов каталога.
type catalogSeed struct {
	name       string
	typ        string
	difficulty string
	kyu, dan   *int
	verified   bool
	checkMode  *string
	day        int // created_at — 2001-01-{day}
}

func ptr[T any](v T) *T { return &v }

// seedCatalog заводит миссии с общим уникальным тегом (им тесты и
// отгораживаются от чужих строк в общей базе) и возвращает id по имени.
func seedCatalog(t *testing.T, pool *pgxpool.Pool, tag string, seeds []catalogSeed) map[string]int64 {
	t.Helper()
	ctx := context.Background()
	var tagID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.tags (name) VALUES ($1) RETURNING id`, tag).Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tags WHERE id = $1`, tagID) })

	ids := make(map[string]int64, len(seeds))
	for _, s := range seeds {
		var checker *string
		if s.checkMode != nil {
			checker = ptr("exit 0")
		}
		var verifiedAt *time.Time
		if s.verified {
			verifiedAt = ptr(time.Now())
		}
		var id int64
		err := pool.QueryRow(ctx, `
			INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, dan_tier, check_mode, checker_script, verified_at, created_at)
			VALUES ($1, $2, $3, 'описание', $4, 71, $5, $6, $7, $8, $9, $10) RETURNING id`,
			s.typ, fmt.Sprintf("%s-%s", tag, s.name), s.name, s.difficulty, s.kyu, s.dan, s.checkMode, checker, verifiedAt,
			time.Date(2001, 1, s.day, 12, 0, 0, 0, time.UTC)).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tasks WHERE id = $1`, id) })
		if _, err := pool.Exec(ctx, `INSERT INTO core.task_tags (task_id, tag_id) VALUES ($1, $2)`, id, tagID); err != nil {
			t.Fatal(err)
		}
		ids[s.name] = id
	}
	return ids
}

// testLevels — таблица ключей «по уровню» для зрителя 5 кю без дана, как
// её строит httpserver.tierRanks: доступные (кю ≤ 5 по номеру ≥ 5) —
// дистанция, недоступные — флаг выше 32-го бита.
func testLevels() []tasksport.TierRank {
	const unavailable = int64(1) << 32
	out := []tasksport.TierRank{}
	for k := 1; k <= tasksdomain.MaxKyuTier; k++ {
		key := int64(k - 5)
		if key < 0 {
			key = -key + unavailable
		}
		out = append(out, tasksport.TierRank{Kyu: k, Key: key})
	}
	for d := 1; d <= tasksdomain.MaxDanTier; d++ {
		out = append(out, tasksport.TierRank{Dan: d, Key: unavailable + 1<<30})
	}
	return append(out, tasksport.TierRank{Key: unavailable + 1<<30})
}

func catalogNames(list []*tasksdomain.Task) []string {
	out := make([]string, len(list))
	for i, t := range list {
		out[i] = t.Title()
	}
	return out
}

func TestCatalogFilterSortAndCounts(t *testing.T) {
	pool := testPool(t)
	r := NewRepository(pool)
	ctx := context.Background()
	tag := fmt.Sprintf("cat%d", time.Now().UnixNano())
	auto := ptr("auto")
	ids := seedCatalog(t, pool, tag, []catalogSeed{
		{name: "A", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 1},
		{name: "B", typ: "code_judge", difficulty: "hard", kyu: ptr(5), verified: true, day: 2},
		{name: "C", typ: "ssh_sandbox", difficulty: "medium", kyu: ptr(6), verified: true, checkMode: auto, day: 3},
		{name: "D", typ: "ssh_sandbox", difficulty: "expert", dan: ptr(2), verified: true, checkMode: auto, day: 4},
		// Не проверена и требует проверки — студент её не видит.
		{name: "E", typ: "code_judge", difficulty: "easy", kyu: ptr(5), day: 5},
		// Песочница без автопроверки проверки не требует — видна всем.
		{name: "F", typ: "ssh_sandbox", difficulty: "easy", kyu: ptr(5), day: 6},
		// Без тира — в конец порядка «по уровню».
		{name: "G", typ: "code_judge", difficulty: "medium", verified: true, day: 7},
	})

	list := func(f tasksport.CatalogFilter, sort tasksport.CatalogSort, offset, limit int) ([]string, tasksport.CatalogCounts) {
		t.Helper()
		f.Tags = []string{tag}
		got, counts, err := r.ListCatalog(ctx, tasksport.CatalogQuery{Filter: f, Sort: sort, Levels: testLevels(), Offset: offset, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		return catalogNames(got), counts
	}
	staff := tasksport.CatalogFilter{}
	student := tasksport.CatalogFilter{VerifiedOnly: true}

	cases := []struct {
		name   string
		filter tasksport.CatalogFilter
		sort   tasksport.CatalogSort
		want   []string
	}{
		{"по дате создания", staff, tasksport.CatalogSortCreated, []string{"A", "B", "C", "D", "E", "F", "G"}},
		{"по уровню", staff, tasksport.CatalogSortLevel, []string{"B", "E", "F", "C", "A", "D", "G"}},
		{"по уровню у студента", student, tasksport.CatalogSortLevel, []string{"B", "F", "C", "A", "D", "G"}},
		{"сначала лёгкие", staff, tasksport.CatalogSortEasy, []string{"E", "F", "A", "C", "G", "B", "D"}},
		{"сначала свежие", staff, tasksport.CatalogSortFresh, []string{"G", "F", "E", "D", "C", "B", "A"}},
		{"ветка DevOps", tasksport.CatalogFilter{Type: tasksdomain.TypeSSHSandbox}, tasksport.CatalogSortLevel, []string{"F", "C", "D"}},
		{"тир и исключения", tasksport.CatalogFilter{KyuTier: ptr(5), ExcludeIDs: []int64{ids["B"]}}, tasksport.CatalogSortLevel, []string{"E", "F"}},
	}
	for _, c := range cases {
		got, _ := list(c.filter, c.sort, 0, 100)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: получили %v, ожидали %v", c.name, got, c.want)
		}
	}

	// Окна по 3 складываются в полный порядок без повторов и пропусков.
	var paged []string
	for offset := 0; offset < 10; offset += 3 {
		page, counts := list(staff, tasksport.CatalogSortLevel, offset, 3)
		if counts.Total != 7 || counts.Hidden != 1 {
			t.Fatalf("счётчики преподавателя: %+v, ожидали 7 и 1 скрытую", counts)
		}
		paged = append(paged, page...)
	}
	if want := []string{"B", "E", "F", "C", "A", "D", "G"}; !slices.Equal(paged, want) {
		t.Errorf("постранично: %v, ожидали %v", paged, want)
	}

	if _, counts := list(student, tasksport.CatalogSortLevel, 0, 0); counts.Total != 6 || counts.Hidden != 0 {
		t.Errorf("счётчики студента: %+v, ожидали 6 и 0", counts)
	}
	if got, counts := list(student, tasksport.CatalogSortLevel, 0, 0); len(got) != 0 || counts.Total != 6 {
		t.Errorf("limit 0 — только счётчики: %v, %+v", got, counts)
	}

	gotIDs, err := r.CatalogIDs(ctx, tasksport.CatalogFilter{VerifiedOnly: true, Tags: []string{tag}}, testLevels())
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := []int64{ids["B"], ids["F"], ids["C"], ids["A"], ids["D"], ids["G"]}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Errorf("CatalogIDs: %v, ожидали %v", gotIDs, wantIDs)
	}

	if _, _, err := r.ListCatalog(ctx, tasksport.CatalogQuery{Sort: "rate"}); err == nil {
		t.Error("порядок, которого tasks не знает, должен быть ошибкой")
	}
}

func TestCatalogTagsCountsVisibleMissions(t *testing.T) {
	pool := testPool(t)
	r := NewRepository(pool)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	rare, common := fmt.Sprintf("tagr%d", stamp), fmt.Sprintf("tagc%d", stamp)
	seedCatalog(t, pool, rare, []catalogSeed{
		{name: "R1", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 1},
		{name: "R2", typ: "code_judge", difficulty: "easy", kyu: ptr(8), day: 2}, // не проверена
	})
	seedCatalog(t, pool, common, []catalogSeed{
		{name: "C1", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 1},
		{name: "C2", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 2},
		{name: "C3", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 3},
	})

	counts := func(verifiedOnly bool) (map[string]int, []string) {
		tags, err := r.CatalogTags(ctx, verifiedOnly, "")
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]int{}
		order := []string{}
		for _, tc := range tags {
			if tc.Tag == rare || tc.Tag == common {
				m[tc.Tag] = tc.Count
				order = append(order, tc.Tag)
			}
		}
		return m, order
	}
	student, order := counts(true)
	if student[rare] != 1 || student[common] != 3 {
		t.Errorf("студент: %v, ожидали %s=1 и %s=3", student, rare, common)
	}
	if !slices.Equal(order, []string{common, rare}) {
		t.Errorf("частый тег первым: %v", order)
	}
	if staff, _ := counts(false); staff[rare] != 2 {
		t.Errorf("преподаватель видит и непроверенную: %v", staff)
	}
}
