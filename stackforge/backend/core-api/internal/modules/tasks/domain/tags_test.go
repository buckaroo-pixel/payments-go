package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeTagsCleansAndDedupes(t *testing.T) {
	got, err := NormalizeTags([]string{" Строки ", "#строки", "##Сети", "", "   ", "linked  list", "сети"})
	if err != nil {
		t.Fatalf("NormalizeTags() вернул ошибку: %v", err)
	}
	want := []string{"строки", "сети", "linked-list"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("NormalizeTags() = %v, want %v", got, want)
	}
}

func TestNormalizeTagsEmptyIsNonNil(t *testing.T) {
	for _, raw := range [][]string{nil, {}, {"", "#", " "}} {
		got, err := NormalizeTags(raw)
		if err != nil {
			t.Fatalf("NormalizeTags(%q) вернул ошибку: %v", raw, err)
		}
		if got == nil || len(got) != 0 {
			t.Errorf("NormalizeTags(%q) = %#v, want пустой не-nil срез", raw, got)
		}
	}
}

func TestNormalizeTagsRejectsTooLong(t *testing.T) {
	if _, err := NormalizeTags([]string{strings.Repeat("я", MaxTagLen+1)}); err == nil {
		t.Error("ожидалась ошибка для тега длиннее MaxTagLen")
	}
	if _, err := NormalizeTags([]string{strings.Repeat("я", MaxTagLen)}); err != nil {
		t.Errorf("тег ровно MaxTagLen должен проходить: %v", err)
	}
}

func TestNormalizeTagsRejectsTooMany(t *testing.T) {
	raw := make([]string, 0, MaxTags+1)
	for i := 0; i <= MaxTags; i++ {
		raw = append(raw, strings.Repeat("a", i+1))
	}
	if _, err := NormalizeTags(raw); err == nil {
		t.Error("ожидалась ошибка для набора больше MaxTags")
	}
	// Повторы не считаются в лимит — считаются уникальные теги.
	dupes := append(raw[:MaxTags:MaxTags], raw[0], "#"+raw[1])
	if _, err := NormalizeTags(dupes); err != nil {
		t.Errorf("повторы не должны превышать лимит: %v", err)
	}
}

// TestNormalizeTagsRejectsComma — тег с запятой не выбрать в фильтре
// каталога (теги там списком через запятую), поэтому его нельзя и завести.
func TestNormalizeTagsRejectsComma(t *testing.T) {
	if _, err := NormalizeTags([]string{"строки", "bfs,графы"}); err == nil {
		t.Fatal("тег с запятой принят")
	}
}

// TestNormalizeTagsWhitelist — символы тега по списку разрешённых.
func TestNormalizeTagsWhitelist(t *testing.T) {
	ok := []string{"строки", "c++", "c#", "node.js", "sha256", "двоичный-подъём", "Ёлка", "2d-графика"}
	if got, err := NormalizeTags(ok); err != nil || len(got) != len(ok) {
		t.Fatalf("допустимые теги отвергнуты: %v, %v", got, err)
	}
	for _, bad := range []string{"a/b", "(скобки)", "кав\"ычки", "эмодзи🙂", "-дефис-в-начале", ".точка", "a_b", "a;b"} {
		if _, err := NormalizeTags([]string{bad}); err == nil {
			t.Errorf("тег %q принят", bad)
		}
	}
}
