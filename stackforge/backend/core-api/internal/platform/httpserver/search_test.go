package httpserver

import (
	"strings"
	"testing"
)

func TestNormalizeSearchQuery(t *testing.T) {
	if _, ok := normalizeSearchQuery(" a "); ok {
		t.Error("запрос из одного символа должен отклоняться")
	}
	if q, ok := normalizeSearchQuery("  go  "); !ok || q != "go" {
		t.Errorf("пробелы обрезаются: %q %v", q, ok)
	}
	long, _ := normalizeSearchQuery(strings.Repeat("я", 500))
	if n := len([]rune(long)); n != searchMaxLen {
		t.Errorf("длина ограничена %d, получили %d", searchMaxLen, n)
	}
}

func TestNewSimilarDTOsEmptyIsNotNull(t *testing.T) {
	if res := newSimilarDTOs(nil, nil, nil); res == nil {
		t.Fatal("пустой список похожих должен быть [], не null")
	}
}

func TestNewSearchResponseEmptyIsNotNull(t *testing.T) {
	res := newSearchResponse(nil, nil)
	if res.Courses == nil || res.Tasks == nil {
		t.Fatal("пустые коллекции должны быть [], не null")
	}
}
