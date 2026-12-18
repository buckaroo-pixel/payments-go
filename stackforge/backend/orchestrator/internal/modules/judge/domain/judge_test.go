package domain

import "testing"

// Случаи сравнения — по strip из Judge0 1.13.1 (isolate_job.rb): что там
// совпадало, должно совпадать и здесь.
func TestOutputMatches(t *testing.T) {
	tests := []struct {
		name             string
		expected, stdout string
		want             bool
	}{
		{"точное совпадение", "3\n", "3\n", true},
		{"нет перевода строки в конце вывода", "3\n", "3", true},
		{"лишние пустые строки в конце", "3", "3\n\n\n", true},
		{"хвостовые пробелы строк", "1 2\n3", "1 2   \n3\t", true},
		{"CRLF", "a\nb\n", "a\r\nb\r\n", true},
		{"ведущие пробелы важны", "3", " 3", false},
		{"пустая строка в середине важна", "a\nb", "a\n\nb", false},
		{"разный текст", "YES", "NO", false},
		{"регистр важен", "Yes", "YES", false},
		{"кириллица", "!рим ,тевирП", "!рим ,тевирП\n", true},
		{"пустой вывод не совпадает даже с пробелами", " \n", "", false},
		{"пробельный вывод совпадает с пробельным ожиданием", "\n", "  \n", true},
		{"NUL в конце строки срезается, как rstrip в Ruby", "x", "x\x00", true},
		{"неразрывный пробел не срезается", "x", "x ", false},
		{"невалидный UTF-8 — сравнение как есть", "a\xff ", "a\xff", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OutputMatches(tt.expected, tt.stdout); got != tt.want {
				t.Errorf("OutputMatches(%q, %q) = %v, ожидали %v", tt.expected, tt.stdout, got, tt.want)
			}
		})
	}
}

func TestStatusBySignal(t *testing.T) {
	for sig, want := range map[int]int{11: 7, 25: 8, 8: 9, 6: 10, 9: 12, 15: 12} {
		if got := StatusBySignal(sig).ID; got != want {
			t.Errorf("StatusBySignal(%d) = %d, ожидали %d", sig, got, want)
		}
	}
}
