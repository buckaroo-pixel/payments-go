package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	courseshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/adapters/in/http"
	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// Экспорт и импорт курса — перенос содержимого между стендами и в резервную
// копию. Документ самодостаточен и не содержит id базы: уроки и задачи
// связаны вложенностью, а не ссылками, поэтому импорт собирает курс заново
// на любом стенде. Входит то же, что копируется при дублировании (см.
// duplicate.go): курс, уроки с теорией и порядком, задачи со всеми полями,
// ярусом, тегами и тест-кейсами. Записи, потоки, сдачи и проверка задач в
// документ не попадают.

const (
	courseDocFormat  = "stackforge.course"
	courseDocVersion = 1

	// maxImportBodyBytes — потолок тела импорта: курс с сотнями тест-кейсов
	// заметно больше общего лимита запроса (1 МиБ).
	maxImportBodyBytes = 16 << 20
	importPath         = "/courses/import"
)

type courseDoc struct {
	Format  string        `json:"format"`
	Version int           `json:"version"`
	Course  courseDocHead `json:"course"`
	// Modules — разделы курса в порядке автора (необязательны); уроки ссылаются
	// на них номером в этом списке.
	Modules []moduleDoc `json:"modules"`
	Lessons []lessonDoc `json:"lessons"`
	// Tasks — задачи курса вне уроков.
	Tasks []taskDoc `json:"tasks"`
}

type courseDocHead struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Highlights  []string `json:"highlights"`
	Type        string   `json:"type"`
	// Audience и PriceRub — для кого курс и сколько стоит; в старых файлах их нет
	// (университетский бесплатный).
	Audience string `json:"audience,omitempty"`
	PriceRub int    `json:"price_rub,omitempty"`
}

type moduleDoc struct {
	Title string `json:"title"`
}

type lessonDoc struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Theory string `json:"theory"`
	// State — draft | published; пусто (старые файлы) — published.
	State string `json:"state,omitempty"`
	// Module — номер раздела в courseDoc.Modules; нет — урок без раздела.
	Module *int      `json:"module,omitempty"`
	Tasks  []taskDoc `json:"tasks"`
}

type taskDoc struct {
	Slug              string        `json:"slug"`
	Title             string        `json:"title"`
	Description       string        `json:"description"`
	Difficulty        string        `json:"difficulty"`
	LanguageID        *int          `json:"language_id,omitempty"`
	CPUTimeLimit      *float64      `json:"cpu_time_limit,omitempty"`
	CheckMode         *string       `json:"check_mode,omitempty"`
	CheckerScript     *string       `json:"checker_script,omitempty"`
	DiagnosticScript  *string       `json:"diagnostic_script,omitempty"`
	SandboxTTLMinutes *int          `json:"sandbox_ttl_minutes,omitempty"`
	KyuTier           *int          `json:"kyu_tier,omitempty"`
	DanTier           *int          `json:"dan_tier,omitempty"`
	Tags              []string      `json:"tags"`
	TestCases         []testCaseDoc `json:"test_cases"`
}

type testCaseDoc struct {
	Name           string `json:"name"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	Hidden         bool   `json:"hidden"`
}

// importCourseRequest — документ экспорта и необязательные переопределения
// названия и slug (без них берутся из документа).
type importCourseRequest struct {
	courseDoc
	Override struct {
		Title string `json:"title"`
		Slug  string `json:"slug"`
	} `json:"override"`
}

func registerCourseTransferRoutes(r chi.Router, svc *composition.Services, canManage func(http.Handler) http.Handler) {
	r.With(canManage).Get("/courses/{id}/export", handleExportCourse(svc))
	r.With(canManage).Post(importPath, handleImportCourse(svc))
}

func handleExportCourse(svc *composition.Services) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		doc, err := buildCourseDoc(r.Context(), svc, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Имя файла — по slug курса, только безопасные символы.
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="course-%s.json"`, safeFileName(doc.Course.Slug)))
		httpx.WriteJSON(w, http.StatusOK, doc)
	}
}

// safeFileName оставляет в имени файла латиницу, цифры, точку, дефис и
// подчёркивание.
func safeFileName(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		}
		return '_'
	}, s)
}

func handleImportCourse(svc *composition.Services) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req importCourseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("файл не похож на экспорт курса: невалидный JSON"))
			return
		}
		doc := req.courseDoc
		if err := validateCourseDoc(&doc); err != nil {
			httpx.WriteError(w, err)
			return
		}
		slug := strings.TrimSpace(req.Override.Slug)
		if slug == "" {
			slug = doc.Course.Slug
		}
		title := strings.TrimSpace(req.Override.Title)
		if title == "" {
			title = doc.Course.Title
		}
		resp, err := importCourseDoc(r.Context(), svc, &doc, slug, title)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, resp)
	}
}

// validateCourseDoc проверяет, что документ — экспорт курса известной версии, и
// приводит nil-срезы к пустым. Содержимое задач проверяет доменный
// конструктор при создании: он же отвечает за инварианты.
func validateCourseDoc(doc *courseDoc) error {
	if doc.Format != courseDocFormat {
		return apperr.Invalid("файл не является экспортом курса StackForge")
	}
	if doc.Version != courseDocVersion {
		return apperr.Invalid(fmt.Sprintf("версия формата %d не поддерживается (нужна %d)", doc.Version, courseDocVersion))
	}
	if strings.TrimSpace(doc.Course.Slug) == "" || strings.TrimSpace(doc.Course.Title) == "" || doc.Course.Type == "" {
		return apperr.Invalid("в файле нет slug, названия или типа курса")
	}
	seen := make(map[string]bool, len(doc.Lessons))
	for _, l := range doc.Lessons {
		if l.Module != nil && (*l.Module < 0 || *l.Module >= len(doc.Modules)) {
			return apperr.Invalid(fmt.Sprintf("урок %q ссылается на несуществующий раздел", l.Slug))
		}
		if seen[l.Slug] {
			return apperr.Invalid(fmt.Sprintf("два урока с одним slug %q", l.Slug))
		}
		seen[l.Slug] = true
	}
	taskSlugs := map[string]bool{}
	check := func(tasks []taskDoc) error {
		for _, t := range tasks {
			if taskSlugs[t.Slug] {
				return apperr.Invalid(fmt.Sprintf("две задачи с одним slug %q", t.Slug))
			}
			taskSlugs[t.Slug] = true
		}
		return nil
	}
	if err := check(doc.Tasks); err != nil {
		return err
	}
	for _, l := range doc.Lessons {
		if err := check(l.Tasks); err != nil {
			return err
		}
	}
	return nil
}

// buildCourseDoc читает курс в документ экспорта.
func buildCourseDoc(ctx context.Context, svc *composition.Services, courseID int64) (*courseDoc, error) {
	src, err := svc.Courses.Query.Get(ctx, courseID)
	if err != nil {
		return nil, err
	}
	lessons, err := svc.Lessons.Query.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	tasks, err := svc.Tasks.Query.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	taskIDs := make([]int64, len(tasks))
	for i, t := range tasks {
		taskIDs[i] = t.ID()
	}
	tags, err := svc.Tasks.Query.TagsBatch(ctx, taskIDs)
	if err != nil {
		return nil, err
	}

	byLesson := make(map[int64][]taskDoc, len(lessons))
	loose := make([]taskDoc, 0)
	for _, t := range tasks {
		cases, err := svc.Tasks.Query.ListTestCases(ctx, t.ID())
		if err != nil {
			return nil, err
		}
		d := toTaskDoc(t, tags[t.ID()], cases)
		if t.LessonID() != nil {
			byLesson[*t.LessonID()] = append(byLesson[*t.LessonID()], d)
		} else {
			loose = append(loose, d)
		}
	}
	modules, err := svc.Lessons.Query.ListModules(ctx, courseID)
	if err != nil {
		return nil, err
	}
	moduleIndex := make(map[int64]int, len(modules))
	moduleDocs := make([]moduleDoc, 0, len(modules))
	for i, m := range modules {
		moduleIndex[m.ID()] = i
		moduleDocs = append(moduleDocs, moduleDoc{Title: m.Title()})
	}
	doc := &courseDoc{
		Format: courseDocFormat, Version: courseDocVersion, Modules: moduleDocs,
		Course: courseDocHead{
			Slug: src.Slug().String(), Title: src.Title(), Description: src.Description(),
			Highlights: src.Highlights(), Type: string(src.Type()),
			Audience: string(src.Audience()), PriceRub: src.PriceRub(),
		},
		Lessons: make([]lessonDoc, 0, len(lessons)),
		Tasks:   loose,
	}
	for _, l := range lessons {
		lt := byLesson[l.ID()]
		if lt == nil {
			lt = []taskDoc{}
		}
		ld := lessonDoc{Slug: l.Slug().String(), Title: l.Title(), Theory: l.Theory(), State: string(l.State()), Tasks: lt}
		if l.ModuleID() != nil {
			if idx, ok := moduleIndex[*l.ModuleID()]; ok {
				ld.Module = &idx
			}
		}
		doc.Lessons = append(doc.Lessons, ld)
	}
	return doc, nil
}

func toTaskDoc(t *tasksdomain.Task, tags []string, cases []*tasksdomain.TestCase) taskDoc {
	d := taskDoc{
		Slug: t.Slug().String(), Title: t.Title(), Description: t.Description(), Difficulty: string(t.Difficulty()),
		LanguageID: t.LanguageID(), CPUTimeLimit: t.CPUTimeLimit(), CheckerScript: t.CheckerScript(),
		DiagnosticScript: t.DiagnosticScript(), SandboxTTLMinutes: t.SandboxTTLMinutes(),
		KyuTier: t.KyuTier(), DanTier: t.DanTier(),
		Tags: append(make([]string, 0, len(tags)), tags...), TestCases: make([]testCaseDoc, 0, len(cases)),
	}
	if m := t.CheckMode(); m != nil {
		s := string(*m)
		d.CheckMode = &s
	}
	for _, c := range cases {
		d.TestCases = append(d.TestCases, testCaseDoc{Name: c.Name(), Input: c.Input(), ExpectedOutput: c.ExpectedOutput(), Hidden: c.Hidden()})
	}
	return d
}

// importCourseDoc собирает по документу новый курс-черновик. Курс создаётся
// первым; любая неудача дальше удаляет его вместе со всем созданным (уроки и
// задачи уходят каскадом), чтобы не оставлять недоделанный черновик.
// Контекст уборки — без отмены: клиент мог оборвать запрос.
func importCourseDoc(ctx context.Context, svc *composition.Services, doc *courseDoc, slug, title string) (resp *duplicateCourseResponse, err error) {
	dst, err := svc.Courses.Command.Create(ctx, slug, title, doc.Course.Description, doc.Course.Highlights, doc.Course.Type,
		coursesdomain.Offer{Audience: coursesdomain.Audience(doc.Course.Audience), PriceRub: doc.Course.PriceRub})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = svc.Courses.Command.Delete(context.WithoutCancel(ctx), dst.ID())
		}
	}()

	tasksCount, unverified := 0, 0
	importTask := func(d taskDoc, lessonID *int64) error {
		nt, err := createTaskFromDoc(ctx, svc, dst.ID(), lessonID, d)
		if err != nil {
			return fmt.Errorf("задача %q: %w", d.Title, err)
		}
		tasksCount++
		if nt.RequiresVerification() {
			unverified++
		}
		return nil
	}
	moduleIDs := make([]int64, len(doc.Modules))
	for i, m := range doc.Modules {
		nm, err := svc.Lessons.Command.CreateModule(ctx, dst.ID(), m.Title)
		if err != nil {
			return nil, fmt.Errorf("раздел %q: %w", m.Title, err)
		}
		moduleIDs[i] = nm.ID()
	}
	for i, l := range doc.Lessons {
		var moduleID *int64
		if l.Module != nil {
			moduleID = &moduleIDs[*l.Module]
		}
		nl, err := svc.Lessons.Command.Create(ctx, dst.ID(), lessonsdomain.Draft{Slug: l.Slug, Title: l.Title, Theory: l.Theory, Position: i + 1, State: lessonsdomain.State(l.State), ModuleID: moduleID})
		if err != nil {
			return nil, fmt.Errorf("урок %q: %w", l.Title, err)
		}
		lid := nl.ID()
		for _, t := range l.Tasks {
			if err := importTask(t, &lid); err != nil {
				return nil, err
			}
		}
	}
	for _, t := range doc.Tasks {
		if err := importTask(t, nil); err != nil {
			return nil, err
		}
	}
	return &duplicateCourseResponse{
		Course:       courseshttp.NewDTO(dst),
		LessonsCount: len(doc.Lessons), TasksCount: tasksCount, UnverifiedTasks: unverified,
	}, nil
}

// createTaskFromDoc создаёт задачу курса по описанию из документа: поля, ярус,
// теги и тест-кейсы. Возвращает задачу в её итоговом состоянии (тест-кейсы
// снимают проверку).
func createTaskFromDoc(ctx context.Context, svc *composition.Services, courseID int64, lessonID *int64, d taskDoc) (*tasksdomain.Task, error) {
	var mode *tasksdomain.CheckMode
	if d.CheckMode != nil {
		m := tasksdomain.CheckMode(*d.CheckMode)
		mode = &m
	}
	nt, err := svc.Tasks.Command.Create(ctx, courseID, tasksdomain.Draft{
		Slug: d.Slug, Title: d.Title, Description: d.Description, Difficulty: tasksdomain.Difficulty(d.Difficulty),
		LessonID: lessonID, LanguageID: d.LanguageID, CPUTimeLimit: d.CPUTimeLimit,
		CheckMode: mode, CheckerScript: d.CheckerScript, DiagnosticScript: d.DiagnosticScript,
		SandboxTTLMinutes: d.SandboxTTLMinutes,
	})
	if err != nil {
		return nil, err
	}
	if (d.KyuTier != nil || d.DanTier != nil) && !(intPtrEq(nt.KyuTier(), d.KyuTier) && intPtrEq(nt.DanTier(), d.DanTier)) {
		if nt, err = svc.Tasks.Command.SetTier(ctx, nt.ID(), d.KyuTier, d.DanTier); err != nil {
			return nil, err
		}
	}
	if len(d.Tags) > 0 {
		if err := svc.Tasks.Command.SetTags(ctx, nt.ID(), d.Tags); err != nil {
			return nil, err
		}
	}
	for _, c := range d.TestCases {
		if _, err := svc.Tasks.Command.AddTestCase(ctx, nt.ID(), c.Name, c.Input, c.ExpectedOutput, c.Hidden); err != nil {
			return nil, err
		}
	}
	if got, err := svc.Tasks.Query.Get(ctx, nt.ID()); err == nil {
		nt = got
	}
	return nt, nil
}
