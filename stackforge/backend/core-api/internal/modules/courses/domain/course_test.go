package domain

import (
	"strings"
	"testing"
)

func TestTypeValid(t *testing.T) {
	cases := map[Type]bool{
		TypeCodeJudge:  true,
		TypeSSHSandbox: true,
		Type("bogus"):  false,
		Type(""):       false,
	}
	for typ, want := range cases {
		if got := typ.Valid(); got != want {
			t.Errorf("Type(%q).Valid() = %v, ожидали %v", typ, got, want)
		}
	}
}

func TestNewSlugRequiresNonEmpty(t *testing.T) {
	if _, err := NewSlug(""); err == nil {
		t.Error("NewSlug(\"\") должен вернуть ошибку")
	}
	slug, err := NewSlug("python-basics")
	if err != nil {
		t.Fatalf("NewSlug() вернул ошибку: %v", err)
	}
	if slug.String() != "python-basics" {
		t.Errorf("String() = %q, ожидали python-basics", slug.String())
	}
}

func TestNewCourseValidatesTitleAndType(t *testing.T) {
	slug, _ := NewSlug("python-basics")

	if _, err := NewCourse(slug, "", "описание", TypeCodeJudge); err == nil {
		t.Error("NewCourse с пустым title должен вернуть ошибку")
	}
	if _, err := NewCourse(slug, "Python", "описание", Type("bogus")); err == nil {
		t.Error("NewCourse с невалидным type должен вернуть ошибку")
	}

	course, err := NewCourse(slug, "Python", "описание", TypeCodeJudge)
	if err != nil {
		t.Fatalf("NewCourse() вернул ошибку: %v", err)
	}
	if course.Title() != "Python" || course.Type() != TypeCodeJudge || course.Slug() != slug {
		t.Errorf("course = %+v, поля не соответствуют переданным", course)
	}
}

func TestCourseRename(t *testing.T) {
	slug, _ := NewSlug("python-basics")
	course, err := NewCourse(slug, "Python", "старое описание", TypeCodeJudge)
	if err != nil {
		t.Fatalf("NewCourse() вернул ошибку: %v", err)
	}

	if err := course.Rename("", "что угодно"); err == nil {
		t.Error("Rename с пустым title должен вернуть ошибку")
	}
	if course.Title() != "Python" {
		t.Error("неудачный Rename не должен менять уже сохранённый title")
	}

	if err := course.Rename("Python для начинающих", "новое описание"); err != nil {
		t.Fatalf("Rename() вернул ошибку: %v", err)
	}
	if course.Title() != "Python для начинающих" || course.Description() != "новое описание" {
		t.Errorf("course после Rename = %+v", course)
	}
	// Тип и slug стабильны — Rename не принимает их и не может изменить.
	if course.Type() != TypeCodeJudge || course.Slug() != slug {
		t.Error("Rename не должен влиять на Type()/Slug()")
	}
}

func newTestCourse(t *testing.T) *Course {
	t.Helper()
	slug, _ := NewSlug("python-basics")
	course, err := NewCourse(slug, "Python", "описание", TypeCodeJudge)
	if err != nil {
		t.Fatalf("NewCourse() вернул ошибку: %v", err)
	}
	return course
}

func TestNewCourseStartsAsDraft(t *testing.T) {
	if state := newTestCourse(t).State(); state != StateDraft {
		t.Errorf("State() = %v, ожидали draft", state)
	}
}

func TestPublishDraftToLive(t *testing.T) {
	course := newTestCourse(t)
	if err := course.Publish(); err != nil {
		t.Fatalf("Publish() вернул ошибку: %v", err)
	}
	if course.State() != StateLive {
		t.Errorf("State() = %v, ожидали live", course.State())
	}
}

func TestPublishRejectsNonDraft(t *testing.T) {
	course := newTestCourse(t)
	if err := course.Publish(); err != nil {
		t.Fatalf("Publish() вернул ошибку: %v", err)
	}
	if err := course.Publish(); err == nil {
		t.Error("повторный Publish() уже опубликованного курса должен вернуть ошибку")
	}
}

func TestArchiveLiveToArchived(t *testing.T) {
	course := newTestCourse(t)
	_ = course.Publish()
	if err := course.Archive(); err != nil {
		t.Fatalf("Archive() вернул ошибку: %v", err)
	}
	if course.State() != StateArchived {
		t.Errorf("State() = %v, ожидали archived", course.State())
	}
}

func TestArchiveRejectsDraft(t *testing.T) {
	course := newTestCourse(t)
	if err := course.Archive(); err == nil {
		t.Error("Archive() черновика должен вернуть ошибку — архивировать можно только идущий курс")
	}
}

func TestUnarchiveArchivedToLive(t *testing.T) {
	course := newTestCourse(t)
	_ = course.Publish()
	_ = course.Archive()
	if err := course.Unarchive(); err != nil {
		t.Fatalf("Unarchive() вернул ошибку: %v", err)
	}
	if course.State() != StateLive {
		t.Errorf("State() = %v, ожидали live", course.State())
	}
}

func TestUnarchiveRejectsNonArchived(t *testing.T) {
	course := newTestCourse(t)
	if err := course.Unarchive(); err == nil {
		t.Error("Unarchive() черновика должен вернуть ошибку")
	}
}

// Хайлайты: пробелы и пустые пункты убираются, результат — не nil; длинный
// пункт и больше шести пунктов — ошибка.
func TestNormalizeHighlights(t *testing.T) {
	got, err := NormalizeHighlights([]string{"  первый ", "", "   ", "второй"})
	if err != nil || len(got) != 2 || got[0] != "первый" || got[1] != "второй" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	empty, err := NormalizeHighlights(nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("пустой список должен быть непустым срезом без элементов: %#v err=%v", empty, err)
	}
	if _, err := NormalizeHighlights([]string{strings.Repeat("я", MaxHighlightLength+1)}); err == nil {
		t.Error("пункт длиннее лимита принят")
	}
	if _, err := NormalizeHighlights([]string{"1", "2", "3", "4", "5", "6", "7"}); err == nil {
		t.Error("больше шести пунктов принято")
	}
	if _, err := NormalizeHighlights([]string{strings.Repeat("я", MaxHighlightLength)}); err != nil {
		t.Errorf("пункт ровно в лимит отвергнут: %v", err)
	}
}
