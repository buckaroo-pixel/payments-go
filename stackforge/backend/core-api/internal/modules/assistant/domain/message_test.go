package domain

import "testing"

func TestNewUserMessageValidation(t *testing.T) {
	if _, err := NewUserMessage(1, "   "); err == nil {
		t.Error("пустое сообщение должно отклоняться")
	}
	long := make([]rune, 4001)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := NewUserMessage(1, string(long)); err == nil {
		t.Error("сообщение длиннее 4000 символов должно отклоняться")
	}

	m, err := NewUserMessage(1, "  привет  ")
	if err != nil {
		t.Fatalf("корректное сообщение отклонено: %v", err)
	}
	if m.Content() != "привет" {
		t.Fatalf("content = %q, пробелы должны быть обрезаны", m.Content())
	}
	if m.Role() != RoleUser {
		t.Fatalf("role = %q", m.Role())
	}
}

func TestNewAssistantMessageRole(t *testing.T) {
	m, err := NewAssistantMessage(1, "ответ")
	if err != nil {
		t.Fatal(err)
	}
	if m.Role() != RoleAssistant {
		t.Fatalf("role = %q", m.Role())
	}
}
