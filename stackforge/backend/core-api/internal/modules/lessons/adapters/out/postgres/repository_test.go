package postgres_test

import (
	"context"
	"errors"
	"testing"

	lessonspostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/adapters/out/postgres"
	lessonsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/port"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Оглавление набора курсов — одним запросом, в порядке прохождения
// (position, затем создание), без смешивания курсов; курса без уроков в
// карте нет.
func TestListOutlinesByCourses(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := lessonspostgres.NewRepository(pool)
	a, b, empty := dbtest.Course(t, pool), dbtest.Course(t, pool), dbtest.Course(t, pool)

	add := func(course int64, title string, position int) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO core.lessons (course_id, slug, title, theory, position) VALUES ($1, $2, $3, 'теория', $4)`,
			course, dbtest.Unique("l"), title, position); err != nil {
			t.Fatal(err)
		}
	}
	add(a, "второй", 2)
	add(a, "первый", 1)
	add(b, "чужой", 1)

	got, err := repo.ListOutlinesByCourses(ctx, []int64{a, b, empty})
	if err != nil {
		t.Fatal(err)
	}
	if len(got[a]) != 2 || got[a][0].Title != "первый" || got[a][1].Title != "второй" {
		t.Fatalf("оглавление курса a: %+v", got[a])
	}
	if len(got[b]) != 1 || got[b][0].CourseID != b {
		t.Fatalf("оглавление курса b: %+v", got[b])
	}
	if _, ok := got[empty]; ok {
		t.Fatal("курса без уроков не должно быть в карте")
	}
}

// Перестановка уроков: position становится 1..N по присланному порядку;
// неполный, лишний или чужой набор — ErrOrderMismatch, порядок не меняется.
func TestReorder(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := lessonspostgres.NewRepository(pool)
	course, other := dbtest.Course(t, pool), dbtest.Course(t, pool)

	add := func(c int64) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO core.lessons (course_id, slug, title, theory, position) VALUES ($1, $2, 'у', '', 0) RETURNING id`,
			c, dbtest.Unique("l")).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b, c, foreign := add(course), add(course), add(course), add(other)

	if err := repo.Reorder(ctx, pool, course, []int64{c, a, b}); err != nil {
		t.Fatal(err)
	}
	outlines, err := repo.ListOutlinesByCourses(ctx, []int64{course})
	if err != nil {
		t.Fatal(err)
	}
	got := outlines[course]
	if len(got) != 3 || got[0].ID != c || got[1].ID != a || got[2].ID != b {
		t.Fatalf("порядок после перестановки: %+v", got)
	}

	for name, ids := range map[string][]int64{
		"неполный": {a, b},
		"лишний":   {a, b, c, foreign},
		"чужой":    {a, b, foreign},
	} {
		if err := repo.Reorder(ctx, pool, course, ids); !errors.Is(err, lessonsport.ErrOrderMismatch) {
			t.Fatalf("%s набор: %v, ожидали ErrOrderMismatch", name, err)
		}
	}
	outlines, _ = repo.ListOutlinesByCourses(ctx, []int64{course})
	if outlines[course][0].ID != c {
		t.Fatal("отклонённая перестановка изменила порядок")
	}
	var pos int
	if err := pool.QueryRow(ctx, `SELECT position FROM core.lessons WHERE id = $1`, foreign).Scan(&pos); err != nil || pos != 0 {
		t.Fatalf("урок чужого курса тронут: position=%d, %v", pos, err)
	}
}

// Урок без позиции встаёт в конец курса, а не в начало; состояние сохраняется
// и счётчики/оглавление различают черновики.
func TestSaveAppendsLessonAndKeepsState(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := lessonspostgres.NewRepository(pool)
	course := dbtest.Course(t, pool)

	save := func(slug string, position int, state lessonsdomain.State) *lessonsdomain.Lesson {
		t.Helper()
		l, err := lessonsdomain.NewLesson(course, lessonsdomain.Draft{Slug: slug, Title: slug, Position: position, State: state})
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, pool, l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	first := save("a", 5, "")
	second := save("b", 0, "")
	hidden := save("c", 0, lessonsdomain.StateDraft)

	if first.Position() != 5 || second.Position() != 6 || hidden.Position() != 7 {
		t.Fatalf("позиции: %d %d %d, ожидали 5 6 7", first.Position(), second.Position(), hidden.Position())
	}
	got, err := repo.FindByID(ctx, hidden.ID())
	if err != nil || got == nil || got.State() != lessonsdomain.StateDraft || got.Published() {
		t.Fatalf("состояние не сохранилось: %+v, %v", got, err)
	}

	outlines, _ := repo.ListOutlinesByCourses(ctx, []int64{course})
	if len(outlines[course]) != 2 {
		t.Fatalf("в оглавлении студента %d уроков, ожидали 2 (без черновика)", len(outlines[course]))
	}
	pub, _ := repo.CountByCourses(ctx, []int64{course}, false)
	all, _ := repo.CountByCourses(ctx, []int64{course}, true)
	if pub[course] != 2 || all[course] != 3 {
		t.Fatalf("счётчики: опубликованных %d, всех %d", pub[course], all[course])
	}
	if ids, _ := repo.ListHiddenIDsByCourses(ctx, []int64{course}); len(ids[course]) != 1 || ids[course][0] != hidden.ID() {
		t.Fatalf("скрытые уроки: %v", ids)
	}

	hidden.Publish()
	if err := repo.Save(ctx, pool, hidden); err != nil {
		t.Fatal(err)
	}
	if again, _ := repo.FindByID(ctx, hidden.ID()); !again.Published() {
		t.Fatal("публикация не сохранилась")
	}
}

// Структура курса: порядок уроков, раздел каждого и порядок разделов задаются
// разом; чужой, лишний или неполный состав — ErrOrderMismatch без изменений;
// удаление раздела оставляет его уроки в курсе без раздела.
func TestApplyStructure(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	repo := lessonspostgres.NewRepository(pool)
	course, other := dbtest.Course(t, pool), dbtest.Course(t, pool)

	newModule := func(courseID int64, title string) *lessonsdomain.Module {
		t.Helper()
		m, err := lessonsdomain.NewModule(courseID, title)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.SaveModule(ctx, pool, m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	newLesson := func(courseID int64, slug string) int64 {
		t.Helper()
		l, err := lessonsdomain.NewLesson(courseID, lessonsdomain.Draft{Slug: slug, Title: slug})
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, pool, l); err != nil {
			t.Fatal(err)
		}
		return l.ID()
	}
	m1, m2 := newModule(course, "Основы"), newModule(course, "Практика")
	if m1.Position() != 1 || m2.Position() != 2 {
		t.Fatalf("позиции разделов: %d %d", m1.Position(), m2.Position())
	}
	foreignModule := newModule(other, "Чужой")
	a, b, c := newLesson(course, "a"), newLesson(course, "b"), newLesson(course, "c")
	foreignLesson := newLesson(other, "x")

	id := func(v int64) *int64 { return &v }
	good := []lessonsdomain.Placement{{LessonID: c}, {LessonID: a, ModuleID: id(m2.ID())}, {LessonID: b, ModuleID: id(m2.ID())}}
	if err := repo.ApplyStructure(ctx, pool, course, good, []int64{m2.ID(), m1.ID()}); err != nil {
		t.Fatal(err)
	}
	lessons, err := repo.ListByCourse(ctx, course)
	if err != nil || len(lessons) != 3 || lessons[0].ID() != c || lessons[1].ID() != a || lessons[2].ID() != b {
		t.Fatalf("порядок уроков: %v, %v", lessons, err)
	}
	if lessons[0].ModuleID() != nil || lessons[1].ModuleID() == nil || *lessons[1].ModuleID() != m2.ID() {
		t.Fatal("разделы уроков не применились")
	}
	modules, _ := repo.ListModulesByCourse(ctx, course)
	if len(modules) != 2 || modules[0].ID() != m2.ID() || modules[1].ID() != m1.ID() {
		t.Fatalf("порядок разделов: %v", modules)
	}

	bad := map[string]struct {
		placements []lessonsdomain.Placement
		modules    []int64
	}{
		"неполные уроки":   {good[:2], []int64{m2.ID(), m1.ID()}},
		"чужой урок":       {[]lessonsdomain.Placement{{LessonID: a}, {LessonID: b}, {LessonID: foreignLesson}}, []int64{m1.ID(), m2.ID()}},
		"чужой раздел":     {[]lessonsdomain.Placement{{LessonID: a, ModuleID: id(foreignModule.ID())}, {LessonID: b}, {LessonID: c}}, []int64{m1.ID(), m2.ID()}},
		"неполные разделы": {good, []int64{m1.ID()}},
	}
	for name, tc := range bad {
		if err := repo.ApplyStructure(ctx, pool, course, tc.placements, tc.modules); !errors.Is(err, lessonsport.ErrOrderMismatch) {
			t.Errorf("%s: %v, ожидали ErrOrderMismatch", name, err)
		}
	}
	if again, _ := repo.ListByCourse(ctx, course); again[0].ID() != c {
		t.Fatal("отклонённая структура изменила порядок")
	}

	if ok, err := repo.DeleteModule(ctx, m2.ID()); err != nil || !ok {
		t.Fatalf("удаление раздела: %v, %v", ok, err)
	}
	after, _ := repo.FindByID(ctx, a)
	if after == nil || after.ModuleID() != nil {
		t.Fatalf("урок раздела должен остаться без раздела: %+v", after)
	}
}
