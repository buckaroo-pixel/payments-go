package domain

import (
	"strings"
	"testing"
)

func TestNewCourseRequestValidation(t *testing.T) {
	if _, err := NewCourseRequest(1, 1, 1, "  "); err == nil {
		t.Error("пустой текст должен быть отклонён")
	}
	if _, err := NewCourseRequest(1, 1, 1, strings.Repeat("я", 2001)); err == nil {
		t.Error("2001 символ должен быть отклонён")
	}
	if _, err := NewCourseRequest(1, 1, 1, strings.Repeat("я", 2000)); err != nil {
		t.Errorf("2000 символов (не байт) допустимы: %v", err)
	}
}

func TestLifecycle(t *testing.T) {
	r, _ := NewCourseRequest(1, 1, 1, "поправить урок 3")
	if err := r.Close(); err == nil {
		t.Error("закрыть новую заявку без взятия в работу нельзя")
	}
	if err := r.Claim(9); err != nil || r.State() != StateInProgress || *r.ClaimedBy() != 9 {
		t.Fatalf("Claim: %v %v", err, r.State())
	}
	if err := r.Claim(10); err == nil {
		t.Error("повторно взять заявку в работу нельзя")
	}
	if err := r.Close(); err != nil || r.State() != StateClosed {
		t.Fatalf("Close: %v", err)
	}
	if err := r.Close(); err == nil {
		t.Error("закрытую заявку повторно закрыть нельзя")
	}
}
