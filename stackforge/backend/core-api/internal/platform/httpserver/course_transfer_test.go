package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Экспорт → JSON → импорт даёт тот же курс черновиком под новым slug: уроки,
// задачи по урокам и вне них, ярус, теги, тест-кейсы. Документ не содержит
// id базы.
func TestExportImportRoundTrip(t *testing.T) {
	svc, pool := opsServices(t)
	seed := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	fx := seedDupCourse(t, svc, func(table string, id int64) { seed.cleanup(table, id) })

	doc, err := buildCourseDoc(ctx, svc, fx.course)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var req importCourseRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	imported := req.courseDoc
	if err := validateCourseDoc(&imported); err != nil {
		t.Fatal(err)
	}
	if len(imported.Lessons) != 2 || len(imported.Lessons[0].Tasks) != 2 || len(imported.Tasks) != 1 {
		t.Fatalf("состав документа: %d уроков, %d задач в первом, %d вне уроков", len(imported.Lessons), len(imported.Lessons[0].Tasks), len(imported.Tasks))
	}

	resp, err := importCourseDoc(ctx, svc, &imported, dbtest.Unique("imp"), "Импортированный")
	if err != nil {
		t.Fatal(err)
	}
	seed.cleanup("courses", resp.Course.ID)
	if resp.Course.State != "draft" || resp.Course.Title != "Импортированный" || resp.LessonsCount != 2 || resp.TasksCount != 3 {
		t.Fatalf("импорт: %+v", resp)
	}

	// Повторный экспорт копии совпадает с исходным документом, кроме slug/названия курса.
	again, err := buildCourseDoc(ctx, svc, resp.Course.ID)
	if err != nil {
		t.Fatal(err)
	}
	again.Course.Slug, again.Course.Title = doc.Course.Slug, doc.Course.Title
	a, _ := json.Marshal(doc)
	b, _ := json.Marshal(again)
	if string(a) != string(b) {
		t.Fatalf("экспорт копии расходится с исходным:\n%s\n%s", a, b)
	}
}

func TestValidateCourseDoc(t *testing.T) {
	ok := func() courseDoc {
		return courseDoc{Format: courseDocFormat, Version: courseDocVersion, Course: courseDocHead{Slug: "s", Title: "t", Type: "code_judge"}}
	}
	if d := ok(); validateCourseDoc(&d) != nil {
		t.Fatal("корректный документ отклонён")
	}
	cases := map[string]func(*courseDoc){
		"чужой формат": func(d *courseDoc) { d.Format = "other" },
		"новая версия": func(d *courseDoc) { d.Version = 2 },
		"нет slug":     func(d *courseDoc) { d.Course.Slug = " " },
		"нет типа":     func(d *courseDoc) { d.Course.Type = "" },
		"дубль урока":  func(d *courseDoc) { d.Lessons = []lessonDoc{{Slug: "a"}, {Slug: "a"}} },
		"дубль задачи": func(d *courseDoc) {
			d.Tasks = []taskDoc{{Slug: "x"}}
			d.Lessons = []lessonDoc{{Slug: "l", Tasks: []taskDoc{{Slug: "x"}}}}
		},
	}
	for name, mutate := range cases {
		d := ok()
		mutate(&d)
		if validateCourseDoc(&d) == nil {
			t.Errorf("%s: документ должен отклоняться", name)
		}
	}
}

// Общий лимит тела запроса — 1 МиБ, и только импорт курса принимает больше.
func TestLimitBodySizeRaisedOnlyForImport(t *testing.T) {
	big := make([]byte, 2<<20)
	read := func(path string) error {
		var got error
		h := limitBodySize(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, got = io.Copy(io.Discard, r.Body)
		}))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, bytes.NewReader(big)))
		return got
	}
	if read("/courses") == nil {
		t.Fatal("обычный маршрут должен упираться в лимит 1 МиБ")
	}
	if err := read(importPath); err != nil {
		t.Fatalf("импорт должен принимать 2 МиБ: %v", err)
	}
}

// Разделы переживают экспорт → JSON → импорт и копирование курса: те же названия,
// порядок и принадлежность уроков; курс без разделов остаётся без них.
func TestModulesSurviveTransfer(t *testing.T) {
	svc, pool := opsServices(t)
	seed := opsSeed{t: t, pool: pool, ctx: context.Background()}
	ctx := context.Background()
	fx := seedDupCourse(t, svc, func(table string, id int64) { seed.cleanup(table, id) })

	m1, err := svc.Lessons.Command.CreateModule(ctx, fx.course, "Основы")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lessons.Command.CreateModule(ctx, fx.course, "Пустой"); err != nil {
		t.Fatal(err)
	}
	one := m1.ID()
	if err := svc.Lessons.Command.ApplyStructure(ctx, fx.course,
		[]lessonsdomain.Placement{{LessonID: fx.lesson1, ModuleID: &one}, {LessonID: fx.lesson2}}, []int64{m1.ID(), m1.ID() + 1}); err != nil {
		t.Fatal(err)
	}

	doc, err := buildCourseDoc(ctx, svc, fx.course)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(doc)
	var req importCourseRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	imported := req.courseDoc
	if err := validateCourseDoc(&imported); err != nil {
		t.Fatal(err)
	}
	resp, err := importCourseDoc(ctx, svc, &imported, dbtest.Unique("mod"), "С разделами")
	if err != nil {
		t.Fatal(err)
	}
	seed.cleanup("courses", resp.Course.ID)

	modules, _ := svc.Lessons.Query.ListModules(ctx, resp.Course.ID)
	lessons, _ := svc.Lessons.Query.ListByCourse(ctx, resp.Course.ID)
	if len(modules) != 2 || modules[0].Title() != "Основы" || modules[1].Title() != "Пустой" {
		t.Fatalf("разделы копии: %v", modules)
	}
	if len(lessons) != 2 || lessons[0].ModuleID() == nil || *lessons[0].ModuleID() != modules[0].ID() || lessons[1].ModuleID() != nil {
		t.Fatalf("принадлежность уроков копии разделам нарушена")
	}

	// Битая ссылка на раздел в файле отклоняется.
	bad := imported
	n := 9
	bad.Lessons = append([]lessonDoc(nil), imported.Lessons...)
	bad.Lessons[0].Module = &n
	if validateCourseDoc(&bad) == nil {
		t.Fatal("ссылка на несуществующий раздел должна отклоняться")
	}
}
