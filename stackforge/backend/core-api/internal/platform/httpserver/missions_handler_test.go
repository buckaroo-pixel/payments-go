package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// missionsResponse — то, что тесту нужно из ответа GET /tasks.
type missionsResponse struct {
	Items []struct {
		ID    int64  `json:"id"`
		State string `json:"state"`
	} `json:"items"`
	NextCursor string `json:"next_cursor"`
	TotalCount int    `json:"total_count"`
}

// GET /tasks целиком на настоящем Postgres: фильтры, которые считают
// разные модули (состояние зрителя — submissions, уровень — rank, отбор —
// tasks), порядки по статистике submissions (rate, popular) под фильтрами,
// total_count под всеми фильтрами и склейка страниц по next_cursor без
// повторов и пропусков.
func TestListMissionsFiltersEndToEnd(t *testing.T) {
	svc, pool := opsServices(t)
	s := opsSeed{t: t, pool: pool, ctx: context.Background()}

	tag := dbtest.Unique("mf")
	tagID := s.id(`INSERT INTO core.tags (name) VALUES ($1) RETURNING id`, tag)
	s.cleanup("tags", tagID)
	mission := func(title, difficulty string, kyu int) int64 {
		id := s.id(`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier, verified_at)
			VALUES ('code_judge', $1, $2, 'описание', $3, 71, $4, now()) RETURNING id`, dbtest.Unique("mf-task"), title, difficulty, kyu)
		s.cleanup("tasks", id)
		s.exec(`INSERT INTO core.task_tags (task_id, tag_id) VALUES ($1, $2)`, id, tagID)
		return id
	}
	t1 := mission("Альфа", "easy", 10)
	t2 := mission("Бета", "hard", 10)
	t3 := mission("Гамма", "medium", 9)
	t4 := mission("Дельта", "easy", 9)
	t5 := mission("Эпсилон", "expert", 8)
	// Непроверенная миссия студенту не видна ни под каким фильтром.
	hidden := s.id(`INSERT INTO core.tasks (type, slug, title, description, difficulty, language_id, kyu_tier)
		VALUES ('code_judge', $1, 'Скрытая', 'описание', 'easy', 71, 10) RETURNING id`, dbtest.Unique("mf-task"))
	s.cleanup("tasks", hidden)
	s.exec(`INSERT INTO core.task_tags (task_id, tag_id) VALUES ($1, $2)`, hidden, tagID)

	viewer, u2, u3 := s.user(nil), s.user(nil), s.user(nil)
	sub := func(task, user int64, status string) {
		s.submission(task, user, status, false, time.Now())
	}
	sub(t1, viewer, "passed")
	sub(t3, viewer, "failed")
	s.submission(t4, viewer, "passed", true, time.Now()) // пробный — задача не начата
	sub(t2, u2, "passed")
	sub(t2, u3, "passed")
	sub(t3, u2, "passed")
	sub(t5, u2, "passed")

	lvl, err := loadViewerLevel(s.ctx, svc.Rank.Query, svc.Duels.Query, viewer)
	if err != nil {
		t.Fatal(err)
	}
	if lvl.Kyu != 10 || lvl.Dan != nil {
		t.Fatalf("ожидали новичка 10 кю, получили %+v", lvl)
	}

	authSvc := auth.NewService("test-secret", nil)
	token, _, err := authSvc.IssueAccessToken(viewer, "viewer@example.com", true, "student")
	if err != nil {
		t.Fatal(err)
	}
	handler := authSvc.Middleware(handleListMissions(svc.Tasks.Query, svc.Submissions.Query, svc.Rank.Query, svc.Duels.Query))
	get := func(query string) (int, missionsResponse) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/tasks?"+query, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var resp missionsResponse
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code, resp
	}
	// all — все страницы по limit=2, склеенные по next_cursor.
	all := func(query string) ([]int64, int) {
		t.Helper()
		var ids []int64
		total, cursor := -1, ""
		for page := 0; page < 10; page++ {
			q := "tags=" + url.QueryEscape(tag) + "&limit=2&" + query
			if cursor != "" {
				q += "&cursor=" + url.QueryEscape(cursor)
			}
			code, resp := get(q)
			if code != http.StatusOK {
				t.Fatalf("%s: код %d", query, code)
			}
			if total >= 0 && resp.TotalCount != total {
				t.Fatalf("%s: total_count плавает: %d и %d", query, total, resp.TotalCount)
			}
			total = resp.TotalCount
			for _, it := range resp.Items {
				ids = append(ids, it.ID)
			}
			if resp.NextCursor == "" {
				return ids, total
			}
			cursor = resp.NextCursor
		}
		t.Fatalf("%s: страницы не кончаются", query)
		return nil, 0
	}

	// Решившие: t2 — двое, t1, t3, t5 — по одному, t4 — никто. Порядок
	// «по уровню» у 10 кю: t1, t2 (10 кю), t3, t4 (9 кю), t5 (8 кю).
	cases := []struct {
		query string
		want  []int64
	}{
		{"sort=level", []int64{t1, t2, t3, t4, t5}},
		{"sort=popular", []int64{t2, t1, t3, t5, t4}},
		{"sort=popular&status=unsolved", []int64{t2, t3, t5, t4}},
		{"sort=level&status=solved", []int64{t1}},
		{"sort=level&status=attempted", []int64{t3}},
		{"sort=rate&status=unsolved&difficulty=easy,medium", []int64{t3, t4}},
		{"sort=level&level=mine", []int64{t1, t2}},
		{"sort=popular&level=stretch", []int64{t3, t4}},
		{"sort=level&tier=k8", []int64{t5}},
		{"sort=hard", []int64{t5, t2, t3, t1, t4}},
		{"sort=points&status=unsolved", []int64{t5, t2, t3, t4}},
		{"sort=title", []int64{t1, t2, t3, t4, t5}},
		{"sort=title&q=" + url.QueryEscape("ЛЬ"), []int64{t1, t4}},
		{"sort=popular&q=" + url.QueryEscape("а") + "&level=stretch&status=unsolved", []int64{t3, t4}},
		{"sort=rate&tier=d1", []int64{}},
		{"sort=level&tag=" + url.QueryEscape(tag), []int64{t1, t2, t3, t4, t5}},
	}
	for _, c := range cases {
		got, total := all(c.query)
		if !slices.Equal(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("%s: %v, ожидали %v", c.query, got, c.want)
		}
		if total != len(c.want) {
			t.Errorf("%s: total_count %d, ожидали %d", c.query, total, len(c.want))
		}
	}

	// Состояние зрителя в строках — то же правило, что у фильтра.
	_, resp := get("tags=" + url.QueryEscape(tag) + "&sort=level")
	states := map[int64]string{}
	for _, it := range resp.Items {
		states[it.ID] = it.State
	}
	if states[t1] != "solved" || states[t3] != "attempted" || states[t4] != "new" {
		t.Errorf("состояния строк: %v", states)
	}

	for _, bad := range []string{"sort=nope", "status=all", "level=high", "tier=k12", "difficulty=trivial", "level=mine&tier=k5"} {
		if code, _ := get(bad); code != http.StatusBadRequest {
			t.Errorf("%s: код %d, ожидали 400", bad, code)
		}
	}
}
