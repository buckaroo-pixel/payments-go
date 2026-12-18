package http

import (
	"net/http/httptest"
	"testing"
)

// Апгрейд WS/подключение к живой песочнице здесь не покрыты — нужен живой
// Docker, которого в этой песочнице нет. Ниже — то, что тестируется без
// него: разбор начального размера терминала из query-параметров.

func TestQueryUint16UsesDefaultWhenMissing(t *testing.T) {
	r := httptest.NewRequest("GET", "/sandboxes/x/terminal", nil)
	if got := queryUint16(r, "cols", 80); got != 80 {
		t.Errorf("queryUint16() = %d, ожидали дефолт 80", got)
	}
}

func TestQueryUint16UsesDefaultWhenInvalid(t *testing.T) {
	r := httptest.NewRequest("GET", "/sandboxes/x/terminal?cols=не-число", nil)
	if got := queryUint16(r, "cols", 80); got != 80 {
		t.Errorf("queryUint16() = %d, ожидали дефолт 80 при невалидном значении", got)
	}
}

func TestQueryUint16UsesDefaultWhenZero(t *testing.T) {
	r := httptest.NewRequest("GET", "/sandboxes/x/terminal?cols=0", nil)
	if got := queryUint16(r, "cols", 80); got != 80 {
		t.Errorf("queryUint16() = %d, ожидали дефолт 80 при cols=0", got)
	}
}

func TestQueryUint16ParsesValue(t *testing.T) {
	r := httptest.NewRequest("GET", "/sandboxes/x/terminal?rows=42", nil)
	if got := queryUint16(r, "rows", 24); got != 42 {
		t.Errorf("queryUint16() = %d, ожидали 42", got)
	}
}
