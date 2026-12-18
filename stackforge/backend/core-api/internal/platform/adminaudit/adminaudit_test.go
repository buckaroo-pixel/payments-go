package adminaudit

import "testing"

func TestPickDetailsKeepsOnlyAllowedFields(t *testing.T) {
	d := pickDetails([]byte(`{"role":"teacher","password":"secret","logins":["a","b"],"course_id":5,"reason":"спам"}`))
	if d["role"] != "teacher" || d["reason"] != "спам" || d["course_id"] != float64(5) || d["logins_count"] != 2 {
		t.Fatalf("детали: %v", d)
	}
	if _, ok := d["password"]; ok {
		t.Fatal("пароль попал в журнал")
	}
}

func TestPickDetailsBadBody(t *testing.T) {
	if d := pickDetails([]byte(`не json`)); len(d) != 0 {
		t.Fatalf("ожидали пусто: %v", d)
	}
}

func TestDescribeAndTarget(t *testing.T) {
	if got := Describe("POST", "/admin/users/{id}/block"); got != "Заблокировал пользователя" {
		t.Fatal(got)
	}
	if got := Describe("POST", "/admin/x"); got != "POST /admin/x" {
		t.Fatal(got)
	}
	if targetKind("/admin/orders/{id}/confirm") != "orders" {
		t.Fatal("kind")
	}
}
