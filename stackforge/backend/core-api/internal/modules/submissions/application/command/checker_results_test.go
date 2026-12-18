package command

import "testing"

// Строка PASS без сообщения не должна съедать следующую CHECK-строку.
func TestParseCheckerResultsBarePass(t *testing.T) {
	out := "CHECK каталог PASS\nCHECK права FAIL нет записи для группы\nCHECK ссылка PASS\n"
	got := parseCheckerResults(out, false)
	if len(got) != 3 {
		t.Fatalf("разобрано %d результатов, ожидали 3: %+v", len(got), got)
	}
	want := []struct {
		name   string
		passed bool
		msg    string
	}{{"каталог", true, ""}, {"права", false, "нет записи для группы"}, {"ссылка", true, ""}}
	for i, w := range want {
		r := got[i]
		msg := ""
		if r.Output != nil {
			msg = *r.Output
		}
		if r.Name != w.name || r.Passed != w.passed || msg != w.msg {
			t.Errorf("результат %d = {%q %v %q}, ожидали {%q %v %q}", i, r.Name, r.Passed, msg, w.name, w.passed, w.msg)
		}
	}
}

// Без CHECK-строк — один синтетический результат по коду выхода.
func TestParseCheckerResultsLegacy(t *testing.T) {
	got := parseCheckerResults("всё хорошо\n", true)
	if len(got) != 1 || !got[0].Passed {
		t.Fatalf("старый формат: %+v", got)
	}
}
