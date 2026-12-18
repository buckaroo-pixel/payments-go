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

// attachTag вешает на задачи ещё один (новый) тег и возвращает его имя.
func attachTag(t *testing.T, pool *pgxpool.Pool, name string, taskIDs ...int64) string {
	t.Helper()
	ctx := context.Background()
	var tagID int64
	if err := pool.QueryRow(ctx, `INSERT INTO core.tags (name) VALUES ($1) RETURNING id`, name).Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM core.tags WHERE id = $1`, tagID) })
	for _, id := range taskIDs {
		if _, err := pool.Exec(ctx, `INSERT INTO core.task_tags (task_id, tag_id) VALUES ($1, $2)`, id, tagID); err != nil {
			t.Fatal(err)
		}
	}
	return name
}

// Новые фильтры каталога (поиск, сложность, все выбранные теги, набор
// тиров, набор id) и порядки (сложные, по названию, больше очков): каждый
// отдельно, в сочетаниях и постранично — окна складываются в полный
// порядок без повторов и пропусков, total_count — под всеми фильтрами.
func TestCatalogFiltersAndNewSorts(t *testing.T) {
	pool := testPool(t)
	r := NewRepository(pool)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	tag := fmt.Sprintf("flt%d", stamp)
	auto := ptr("auto")
	ids := seedCatalog(t, pool, tag, []catalogSeed{
		{name: "Жук", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 1},
		{name: "арбуз", typ: "code_judge", difficulty: "hard", kyu: ptr(5), verified: true, day: 2},
		{name: "Ёжик в тумане", typ: "ssh_sandbox", difficulty: "medium", kyu: ptr(6), verified: true, checkMode: auto, day: 3},
		{name: "ель 100%", typ: "ssh_sandbox", difficulty: "expert", dan: ptr(2), verified: true, checkMode: auto, day: 4},
		{name: "Яблоко", typ: "code_judge", difficulty: "easy", kyu: ptr(5), verified: true, day: 5},
		{name: "Alpha", typ: "code_judge", difficulty: "medium", verified: true, day: 6},
		{name: "банан", typ: "code_judge", difficulty: "hard", kyu: ptr(4), verified: true, day: 7},
	})
	loops := attachTag(t, pool, fmt.Sprintf("fltloops%d", stamp), ids["Жук"], ids["арбуз"], ids["банан"], ids["Яблоко"])
	strs := attachTag(t, pool, fmt.Sprintf("fltstr%d", stamp), ids["арбуз"], ids["Яблоко"], ids["ель 100%"])

	list := func(f tasksport.CatalogFilter, sort tasksport.CatalogSort, offset, limit int) ([]string, int) {
		t.Helper()
		f.Tags = append(f.Tags, tag)
		got, counts, err := r.ListCatalog(ctx, tasksport.CatalogQuery{Filter: f, Sort: sort, Levels: testLevels(), Offset: offset, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		return catalogNames(got), counts.Total
	}
	easyHard := []tasksdomain.Difficulty{tasksdomain.DifficultyEasy, tasksdomain.DifficultyHard}

	cases := []struct {
		name   string
		filter tasksport.CatalogFilter
		sort   tasksport.CatalogSort
		want   []string
	}{
		// Уровень зрителя — 5 кю (testLevels): 5 кю, 6 кю, 8 кю доступны,
		// 4 кю и дан — нет, без тира — в конце.
		{"сначала сложные", tasksport.CatalogFilter{}, tasksport.CatalogSortHard, []string{"ель 100%", "арбуз", "банан", "Ёжик в тумане", "Alpha", "Яблоко", "Жук"}},
		// ICU ru-RU: ё и е равны на первом уровне (Ёжик раньше ель по второй
		// букве), регистр не разводит слова, латиница — после кириллицы.
		{"по названию", tasksport.CatalogFilter{}, tasksport.CatalogSortTitle, []string{"арбуз", "банан", "Ёжик в тумане", "ель 100%", "Жук", "Яблоко", "Alpha"}},
		{"больше очков", tasksport.CatalogFilter{}, tasksport.CatalogSortPoints, []string{"ель 100%", "арбуз", "банан", "Ёжик в тумане", "Alpha", "Яблоко", "Жук"}},
		{"поиск без регистра", tasksport.CatalogFilter{Query: "ЁЖИК"}, tasksport.CatalogSortLevel, []string{"Ёжик в тумане"}},
		{"поиск подстроки", tasksport.CatalogFilter{Query: "ан"}, tasksport.CatalogSortTitle, []string{"банан", "Ёжик в тумане"}},
		{"процент в поиске — буквально", tasksport.CatalogFilter{Query: "0%"}, tasksport.CatalogSortLevel, []string{"ель 100%"}},
		{"поиск по тегу, «#» отбрасывается", tasksport.CatalogFilter{Query: "#FLTSTR"}, tasksport.CatalogSortLevel, []string{"арбуз", "Яблоко", "ель 100%"}},
		{"подчёркивание в поиске — буквально", tasksport.CatalogFilter{Query: "_"}, tasksport.CatalogSortLevel, []string{}},
		{"сложность — любая из", tasksport.CatalogFilter{Difficulties: easyHard}, tasksport.CatalogSortLevel, []string{"арбуз", "Яблоко", "Жук", "банан"}},
		{"все выбранные теги", tasksport.CatalogFilter{Tags: []string{loops, strs}}, tasksport.CatalogSortLevel, []string{"арбуз", "Яблоко"}},
		{"один тег", tasksport.CatalogFilter{Tags: []string{strs}}, tasksport.CatalogSortLevel, []string{"арбуз", "Яблоко", "ель 100%"}},
		{"набор тиров", tasksport.CatalogFilter{ByTiers: true, Tiers: []tasksport.Tier{{Kyu: 5}, {Dan: 2}}}, tasksport.CatalogSortLevel, []string{"арбуз", "Яблоко", "ель 100%"}},
		{"тир «без тира»", tasksport.CatalogFilter{ByTiers: true, Tiers: []tasksport.Tier{{}}}, tasksport.CatalogSortLevel, []string{"Alpha"}},
		{"пустой набор тиров — ничего", tasksport.CatalogFilter{ByTiers: true}, tasksport.CatalogSortLevel, []string{}},
		{"только эти id", tasksport.CatalogFilter{ByIDs: true, IncludeIDs: []int64{ids["Жук"], ids["Alpha"]}}, tasksport.CatalogSortLevel, []string{"Жук", "Alpha"}},
		{"пустой набор id — ничего", tasksport.CatalogFilter{ByIDs: true}, tasksport.CatalogSortLevel, []string{}},
		{"id без исключённых", tasksport.CatalogFilter{ByIDs: true, IncludeIDs: []int64{ids["Жук"], ids["Alpha"]}, ExcludeIDs: []int64{ids["Жук"]}}, tasksport.CatalogSortLevel, []string{"Alpha"}},
		{
			"всё вместе",
			tasksport.CatalogFilter{
				Type: tasksdomain.TypeCodeJudge, Tags: []string{loops}, Difficulties: easyHard, Query: "б",
				ByTiers: true, Tiers: []tasksport.Tier{{Kyu: 5}, {Kyu: 4}}, ExcludeIDs: []int64{ids["банан"]},
			},
			tasksport.CatalogSortHard,
			[]string{"арбуз", "Яблоко"},
		},
	}
	for _, c := range cases {
		got, total := list(c.filter, c.sort, 0, 100)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: получили %v, ожидали %v", c.name, got, c.want)
		}
		if total != len(c.want) {
			t.Errorf("%s: total_count %d, ожидали %d", c.name, total, len(c.want))
		}
	}

	// Постранично по 2 — для каждого порядка и под фильтром.
	filtered := tasksport.CatalogFilter{Difficulties: []tasksdomain.Difficulty{tasksdomain.DifficultyEasy, tasksdomain.DifficultyHard, tasksdomain.DifficultyMedium}}
	for _, sort := range []tasksport.CatalogSort{
		tasksport.CatalogSortCreated, tasksport.CatalogSortLevel, tasksport.CatalogSortEasy, tasksport.CatalogSortHard,
		tasksport.CatalogSortFresh, tasksport.CatalogSortTitle, tasksport.CatalogSortPoints,
	} {
		for _, f := range []tasksport.CatalogFilter{{}, filtered} {
			whole, total := list(f, sort, 0, 100)
			var paged []string
			for offset := 0; offset < total+2; offset += 2 {
				page, pageTotal := list(f, sort, offset, 2)
				if pageTotal != total {
					t.Fatalf("%q: total_count плавает между страницами: %d и %d", sort, pageTotal, total)
				}
				paged = append(paged, page...)
			}
			if !slices.Equal(paged, whole) {
				t.Errorf("%q постранично: %v, целиком: %v", sort, paged, whole)
			}
		}
	}

	// CatalogIDs уважает новые фильтры (основа порядков rate/popular).
	gotIDs, err := r.CatalogIDs(ctx, tasksport.CatalogFilter{Tags: []string{tag, strs}, Query: "Я"}, testLevels())
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{ids["Яблоко"]}; !slices.Equal(gotIDs, want) {
		t.Errorf("CatalogIDs под фильтром: %v, ожидали %v", gotIDs, want)
	}
}

// Чипы тегов по ветке: только теги миссий этой ветки и их число в ней.
func TestCatalogTagsByBranch(t *testing.T) {
	pool := testPool(t)
	r := NewRepository(pool)
	ctx := context.Background()
	tag := fmt.Sprintf("tagb%d", time.Now().UnixNano())
	seedCatalog(t, pool, tag, []catalogSeed{
		{name: "K1", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 1},
		{name: "K2", typ: "code_judge", difficulty: "easy", kyu: ptr(8), verified: true, day: 2},
		{name: "S1", typ: "ssh_sandbox", difficulty: "easy", kyu: ptr(8), checkMode: ptr("auto"), verified: true, day: 3},
	})
	count := func(branch tasksdomain.Type) int {
		tags, err := r.CatalogTags(ctx, true, branch)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range tags {
			if tc.Tag == tag {
				return tc.Count
			}
		}
		return 0
	}
	if all, code, ops := count(""), count(tasksdomain.TypeCodeJudge), count(tasksdomain.TypeSSHSandbox); all != 3 || code != 2 || ops != 1 {
		t.Errorf("тег по веткам: все %d, программирование %d, DevOps %d — ожидали 3, 2, 1", all, code, ops)
	}
}
