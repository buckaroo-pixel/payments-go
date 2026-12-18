package domain

import "testing"

func TestNewDemoRequestValidation(t *testing.T) {
	if _, err := NewDemoRequest("МГТУ им. Баумана", "Анна Петрова", "anna@bmstu.ru", "", ""); err != nil {
		t.Fatalf("корректная заявка отклонена: %v", err)
	}
	bad := []struct{ inst, name, email string }{
		{"", "Анна", "a@b.ru"},
		{"МГТУ", "", "a@b.ru"},
		{"МГТУ", "Анна", "не-почта"},
		{"МГТУ", "Анна", "Анна <a@b.ru>"},
	}
	for _, c := range bad {
		if _, err := NewDemoRequest(c.inst, c.name, c.email, "", ""); err == nil {
			t.Errorf("заявка %+v должна отклоняться", c)
		}
	}
}

func TestDemoRequestStateTransitions(t *testing.T) {
	r, _ := NewDemoRequest("МГТУ", "Анна", "a@b.ru", "", "")
	if err := r.SetState(StateInProgress); err != nil {
		t.Fatal(err)
	}
	if err := r.SetState(StateNew); err == nil {
		t.Error("назад в new нельзя")
	}
	if err := r.SetState(StateClosed); err != nil {
		t.Fatal(err)
	}
	if err := r.SetState(StateInProgress); err == nil {
		t.Error("из closed никуда")
	}
}
