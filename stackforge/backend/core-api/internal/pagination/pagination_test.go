package pagination

import (
	"net/http"
	"net/url"
	"testing"
)

func requestWithQuery(t *testing.T, rawQuery string) *http.Request {
	t.Helper()
	return &http.Request{URL: &url.URL{RawQuery: rawQuery}}
}

func TestParseParamsDefaults(t *testing.T) {
	p := ParseParams(requestWithQuery(t, ""))
	if p.Limit != DefaultLimit {
		t.Errorf("Limit = %d, ожидали DefaultLimit=%d", p.Limit, DefaultLimit)
	}
	if p.Cursor != 0 {
		t.Errorf("Cursor = %d, ожидали 0", p.Cursor)
	}
}

func TestParseParamsValidValues(t *testing.T) {
	p := ParseParams(requestWithQuery(t, "limit=10&cursor=42"))
	if p.Limit != 10 {
		t.Errorf("Limit = %d, ожидали 10", p.Limit)
	}
	if p.Cursor != 42 {
		t.Errorf("Cursor = %d, ожидали 42", p.Cursor)
	}
}

func TestParseParamsLimitClampedToMax(t *testing.T) {
	p := ParseParams(requestWithQuery(t, "limit=100000"))
	if p.Limit != MaxLimit {
		t.Errorf("Limit = %d, ожидали MaxLimit=%d", p.Limit, MaxLimit)
	}
}

func TestParseParamsInvalidValuesFallBackToDefaults(t *testing.T) {
	cases := []string{
		"limit=abc",
		"limit=-5",
		"limit=0",
		"cursor=abc",
		"cursor=-1",
	}
	for _, query := range cases {
		t.Run(query, func(t *testing.T) {
			p := ParseParams(requestWithQuery(t, query))
			if p.Limit <= 0 || p.Limit > MaxLimit {
				t.Errorf("Limit=%d вне допустимого диапазона для запроса %q", p.Limit, query)
			}
			if p.Cursor < 0 {
				t.Errorf("Cursor=%d не должен быть отрицательным для запроса %q", p.Cursor, query)
			}
		})
	}
}

func TestNewPageNilItemsBecomeEmptySlice(t *testing.T) {
	page := NewPage[string](nil, Params{Limit: 20}, 0)
	if page.Items == nil {
		t.Error("NewPage не должен оставлять Items = nil — JSON отдал бы null вместо []")
	}
	if len(page.Items) != 0 {
		t.Errorf("len(Items) = %d, ожидали 0", len(page.Items))
	}
}

func TestNewPagePreservesItemsAndTotal(t *testing.T) {
	items := []int{1, 2, 3}
	page := NewPage(items, Params{Limit: 20}, 99)
	if len(page.Items) != 3 {
		t.Errorf("len(Items) = %d, ожидали 3", len(page.Items))
	}
	if page.TotalCount != 99 {
		t.Errorf("TotalCount = %d, ожидали 99", page.TotalCount)
	}
	if page.Limit != 20 {
		t.Errorf("Limit = %d, ожидали 20", page.Limit)
	}
}
