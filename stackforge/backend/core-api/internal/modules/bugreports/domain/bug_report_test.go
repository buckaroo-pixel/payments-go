package domain

import (
	"strings"
	"testing"
)

func TestNewBugReport(t *testing.T) {
	if _, err := NewBugReport(1, "  коротко ", "/", ""); err == nil {
		t.Error("слишком короткое описание должно отвергаться")
	}
	if _, err := NewBugReport(1, strings.Repeat("я", maxBody+1), "/", ""); err == nil {
		t.Error("слишком длинное описание должно отвергаться")
	}
	r, err := NewBugReport(1, "Кнопка «Отправить» не нажимается", strings.Repeat("/", 500), "UA")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.PagePath()) != maxPagePath || r.State() != StateNew {
		t.Errorf("страница не обрезана или статус не new: %d %s", len(r.PagePath()), r.State())
	}
}

func TestSetState(t *testing.T) {
	r, _ := NewBugReport(1, "Описание проблемы подробно", "", "")
	if err := r.SetState(StateClosed); err != nil || r.State() != StateClosed {
		t.Fatalf("закрытие: %v", err)
	}
	if err := r.SetState("weird"); err == nil {
		t.Error("неизвестный статус должен отвергаться")
	}
}
