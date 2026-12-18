package domain

import "testing"

func TestNewTeacherNoteRejectsEmpty(t *testing.T) {
	if _, err := NewTeacherNote(1, 2, "   "); err == nil {
		t.Fatal("NewTeacherNote() с пустым текстом должен вернуть ошибку")
	}
}

func TestNewTeacherNoteTrimsWhitespace(t *testing.T) {
	n, err := NewTeacherNote(1, 2, "  привет  ")
	if err != nil {
		t.Fatalf("NewTeacherNote() вернул ошибку: %v", err)
	}
	if n.Body() != "привет" {
		t.Errorf("Body() = %q, ожидали обрезанный текст", n.Body())
	}
}

func TestNewTeacherNoteAcceptsExactly200Runes(t *testing.T) {
	body := make([]rune, maxNoteLen)
	for i := range body {
		body[i] = 'а'
	}
	if _, err := NewTeacherNote(1, 2, string(body)); err != nil {
		t.Errorf("NewTeacherNote() с ровно 200 символами вернул ошибку: %v", err)
	}
}

func TestNewTeacherNoteRejectsOver200Runes(t *testing.T) {
	body := make([]rune, maxNoteLen+1)
	for i := range body {
		body[i] = 'а'
	}
	if _, err := NewTeacherNote(1, 2, string(body)); err == nil {
		t.Fatal("NewTeacherNote() с 201 символом должен вернуть ошибку")
	}
}

func TestNewTeacherNoteCountsRunesNotBytes(t *testing.T) {
	// Кириллица — 2 байта на символ в UTF-8; правило — 200 символов, не байт.
	body := make([]rune, maxNoteLen)
	for i := range body {
		body[i] = 'ё'
	}
	if _, err := NewTeacherNote(1, 2, string(body)); err != nil {
		t.Errorf("NewTeacherNote() посчитал байты вместо символов: %v", err)
	}
}
