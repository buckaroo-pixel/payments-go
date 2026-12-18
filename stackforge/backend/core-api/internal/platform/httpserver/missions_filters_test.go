package httpserver

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	rankdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/domain"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// tooManyTags — на один разный тег больше, чем бывает у задачи.
func tooManyTags() string {
	tags := make([]string, tasksdomain.MaxTags+1)
	for i := range tags {
		tags[i] = fmt.Sprintf("t%d", i)
	}
	return strings.Join(tags, ",")
}

// Неверные значения фильтров и порядка — 400 (apperr.Invalid), а не
// молчаливый сброс к умолчанию.
func TestParseCatalogParamsRejectsBadValues(t *testing.T) {
	bad := []string{
		"sort=random",
		"branch=python",
		"difficulty=easy,insane",
		"status=done",
		"level=mine2",
		"tier=k0",
		"tier=k11",
		"tier=d8",
		"tier=x3",
		"tier=k05",
		"tier=k",
		"level=mine&tier=k5",
		"q=" + strings.Repeat("я", maxCatalogQuery+1),
		"tags=" + tooManyTags(),
		"tags=" + strings.Repeat("a", tasksdomain.MaxTagLen+1),
	}
	for _, raw := range bad {
		q, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatal(err)
		}
		_, err = parseCatalogParams(q)
		if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindInvalid {
			t.Errorf("%q: ожидали ошибку ввода, получили %v", raw, err)
			continue
		}
		// Через httpx ошибка разбора уходит 400.
		rec := httptest.NewRecorder()
		httpx.WriteError(rec, err)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q: код ответа %d, ожидали 400", raw, rec.Code)
		}
	}
}

func TestParseCatalogParams(t *testing.T) {
	q, _ := url.ParseQuery("sort=popular&branch=ssh_sandbox&tags=Linux,%20bash&tags=bash&tag=%23net&difficulty=hard,easy,hard&q=%20%20ёж%20&status=attempted&tier=d3")
	p, err := parseCatalogParams(q)
	if err != nil {
		t.Fatal(err)
	}
	if p.sort != sortPopular || p.branch != tasksdomain.TypeSSHSandbox || p.status != statusAttempted {
		t.Errorf("sort/branch/status: %+v", p)
	}
	if want := []string{"linux", "bash", "net"}; !slices.Equal(p.tags, want) {
		t.Errorf("теги %v, ожидали %v (нормализация, повторы, старый ?tag=)", p.tags, want)
	}
	if want := []tasksdomain.Difficulty{tasksdomain.DifficultyHard, tasksdomain.DifficultyEasy}; !slices.Equal(p.difficulties, want) {
		t.Errorf("сложности %v, ожидали %v", p.difficulties, want)
	}
	if p.query != "ёж" {
		t.Errorf("поиск обрезается: %q", p.query)
	}
	if p.tier == nil || *p.tier != (tasksport.Tier{Dan: 3}) {
		t.Errorf("тир %+v, ожидали 3 дан", p.tier)
	}

	empty, err := parseCatalogParams(url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	if empty.sort != "" || empty.tags == nil || empty.difficulties == nil || empty.tier != nil || empty.level != "" {
		t.Errorf("без параметров — без фильтров: %+v", empty)
	}
	for _, s := range []string{"level", "easy", "hard", "fresh", "rate", "popular", "points", "title"} {
		if _, err := parseCatalogParams(url.Values{"sort": {s}}); err != nil {
			t.Errorf("sort=%s: %v", s, err)
		}
	}
	if p, err := parseCatalogParams(url.Values{"tier": {"k10"}}); err != nil || *p.tier != (tasksport.Tier{Kyu: 10}) {
		t.Errorf("tier=k10: %+v, %v", p.tier, err)
	}
}

// «Мой уровень» — ровно тиры, доступные по rankdomain.Available; «на
// вырост» — ступень выше (nextTier), у 7 дана — пустой набор.
func TestTierFilter(t *testing.T) {
	two, seven := 2, 7
	for _, lvl := range []viewerLevel{{Kyu: 5}, {Kyu: 10}, {Kyu: 1}, {Kyu: 1, Dan: &two}} {
		by, tiers := tierFilter(lvl, catalogParams{level: levelMine})
		if !by || tiers == nil {
			t.Fatalf("%+v: фильтр «мой уровень» не включён", lvl)
		}
		for _, tr := range allTiers() {
			kyu, dan := tierPtrs(tr)
			want := rankdomain.Available(lvl.Kyu, lvl.Dan, kyu, dan)
			if got := slices.Contains(tiers, tr); got != want {
				t.Errorf("%+v: тир %+v в «моём уровне» = %v, rankdomain.Available = %v", lvl, tr, got, want)
			}
		}
	}

	cases := []struct {
		lvl  viewerLevel
		want []tasksport.Tier
	}{
		{viewerLevel{Kyu: 6}, []tasksport.Tier{{Kyu: 5}}},
		{viewerLevel{Kyu: 1}, []tasksport.Tier{{Dan: 1}}},
		{viewerLevel{Kyu: 1, Dan: &two}, []tasksport.Tier{{Dan: 3}}},
		{viewerLevel{Kyu: 1, Dan: &seven}, []tasksport.Tier{}},
	}
	for _, c := range cases {
		by, tiers := tierFilter(c.lvl, catalogParams{level: levelStretch})
		if !by || tiers == nil || !slices.Equal(tiers, c.want) {
			t.Errorf("на вырост у %+v: %v %v, ожидали %v", c.lvl, by, tiers, c.want)
		}
	}

	if by, tiers := tierFilter(viewerLevel{Kyu: 5}, catalogParams{tier: &tasksport.Tier{Kyu: 3}}); !by || !slices.Equal(tiers, []tasksport.Tier{{Kyu: 3}}) {
		t.Errorf("точный тир: %v %v", by, tiers)
	}
	if by, _ := tierFilter(viewerLevel{Kyu: 5}, catalogParams{}); by {
		t.Error("без level/tier фильтра по тиру нет")
	}
}

func TestApplyStatus(t *testing.T) {
	solved, attempted := []int64{1, 2}, []int64{3}
	var f tasksport.CatalogFilter
	applyStatus(&f, statusSolved, solved, attempted)
	if !f.ByIDs || !slices.Equal(f.IncludeIDs, solved) {
		t.Errorf("решённые: %+v", f)
	}
	f = tasksport.CatalogFilter{}
	applyStatus(&f, statusAttempted, solved, attempted)
	if !f.ByIDs || !slices.Equal(f.IncludeIDs, attempted) {
		t.Errorf("начатые: %+v", f)
	}
	f = tasksport.CatalogFilter{ExcludeIDs: []int64{9}}
	applyStatus(&f, statusUnsolved, solved, attempted)
	if f.ByIDs || !slices.Equal(f.ExcludeIDs, []int64{9, 1, 2}) {
		t.Errorf("не решённые — без решённых, начатые остаются: %+v", f)
	}
	f = tasksport.CatalogFilter{}
	applyStatus(&f, "", solved, attempted)
	if f.ByIDs || len(f.ExcludeIDs) != 0 {
		t.Errorf("без статуса фильтр не меняется: %+v", f)
	}
}
