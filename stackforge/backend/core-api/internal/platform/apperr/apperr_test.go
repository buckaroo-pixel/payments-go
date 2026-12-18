package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestConstructorsSetKindAndMessage(t *testing.T) {
	cases := []struct {
		name string
		err  error
		kind Kind
	}{
		{"Invalid", Invalid("плохой запрос"), KindInvalid},
		{"NotFound", NotFound("не нашли"), KindNotFound},
		{"Conflict", Conflict("уже есть"), KindConflict},
		{"Forbidden", Forbidden("нельзя"), KindForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, ok := As(tc.err)
			if !ok {
				t.Fatalf("As() не распознал ошибку как *Error")
			}
			if e.Kind != tc.kind {
				t.Errorf("Kind = %v, ожидали %v", e.Kind, tc.kind)
			}
			if e.Error() != e.Msg {
				t.Errorf("Error() = %q, ожидали Msg %q", e.Error(), e.Msg)
			}
		})
	}
}

func TestAsUnwrapsWrappedError(t *testing.T) {
	wrapped := fmt.Errorf("контекст: %w", NotFound("курс не найден"))

	e, ok := As(wrapped)
	if !ok {
		t.Fatalf("As() должен доставать *Error из обёрнутой ошибки через errors.As")
	}
	if e.Kind != KindNotFound {
		t.Errorf("Kind = %v, ожидали KindNotFound", e.Kind)
	}
}

func TestAsFalseForPlainError(t *testing.T) {
	if _, ok := As(errors.New("обычная ошибка")); ok {
		t.Error("As() не должен находить *Error там, где его нет")
	}
}

func TestIsNotFound(t *testing.T) {
	if !IsNotFound(NotFound("нет")) {
		t.Error("IsNotFound(NotFound(...)) должен быть true")
	}
	if IsNotFound(Invalid("нет")) {
		t.Error("IsNotFound(Invalid(...)) должен быть false")
	}
	if IsNotFound(errors.New("не наша ошибка")) {
		t.Error("IsNotFound(обычная ошибка) должен быть false")
	}
	if IsNotFound(nil) {
		t.Error("IsNotFound(nil) должен быть false")
	}
}
