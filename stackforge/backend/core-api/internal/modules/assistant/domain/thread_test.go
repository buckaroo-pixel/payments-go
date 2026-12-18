package domain

import "testing"

func TestThreadAutoTitleOnlyBeforeFirstMessage(t *testing.T) {
	th := NewThread(1)
	if !th.IsUntitled() {
		t.Fatal("новый тред должен быть untitled")
	}
	th.AutoTitle("Как устроены дуэли на платформе и что происходит при истечении таймера гонки")
	if th.IsUntitled() {
		t.Fatal("после AutoTitle тред не должен быть untitled")
	}
	if n := len([]rune(th.Title())); n > 41 { // 40 символов + «…»
		t.Fatalf("заголовок длиннее ожидаемого (%d символов): %q", n, th.Title())
	}
}

func TestThreadRenameValidation(t *testing.T) {
	th := NewThread(1)
	if err := th.Rename(""); err == nil {
		t.Error("пустое название должно отклоняться")
	}
	if err := th.Rename("   "); err == nil {
		t.Error("название из пробелов должно отклоняться")
	}
	long := make([]rune, 101)
	for i := range long {
		long[i] = 'a'
	}
	if err := th.Rename(string(long)); err == nil {
		t.Error("название длиннее 100 символов должно отклоняться")
	}
	if err := th.Rename("Мой чат"); err != nil {
		t.Fatalf("корректное название отклонено: %v", err)
	}
	if th.Title() != "Мой чат" {
		t.Fatalf("title = %q", th.Title())
	}
}
