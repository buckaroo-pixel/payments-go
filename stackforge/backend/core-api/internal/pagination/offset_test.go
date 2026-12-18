package pagination

import (
	"encoding/json"
	"testing"
)

func TestOffsetCursorRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 20, 12345} {
		if got := DecodeOffsetCursor(EncodeOffsetCursor(n)); got != n {
			t.Errorf("курсор %d превратился в %d", n, got)
		}
	}
}

func TestDecodeOffsetCursorGarbageIsZero(t *testing.T) {
	for _, c := range []string{"", "20", "!!!", EncodeOffsetCursor(-5), "bzp4"} {
		if got := DecodeOffsetCursor(c); got != 0 {
			t.Errorf("битый курсор %q дал смещение %d, ожидали 0", c, got)
		}
	}
}

func TestParseOffsetParams(t *testing.T) {
	p := ParseOffsetParams(requestWithQuery(t, "limit=500&cursor="+EncodeOffsetCursor(40)))
	if p.Limit != MaxLimit || p.Offset != 40 {
		t.Errorf("получили %+v, ожидали limit=%d offset=40", p, MaxLimit)
	}
	d := ParseOffsetParams(requestWithQuery(t, ""))
	if d.Limit != DefaultLimit || d.Offset != 0 {
		t.Errorf("дефолты: %+v", d)
	}
}

func TestNewOffsetPageNextCursor(t *testing.T) {
	p := NewOffsetPage([]int{1, 2}, OffsetParams{Limit: 2, Offset: 0}, 5)
	if DecodeOffsetCursor(p.NextCursor) != 2 {
		t.Errorf("следующая страница должна начинаться со 2, курсор %q", p.NextCursor)
	}
	last := NewOffsetPage([]int{5}, OffsetParams{Limit: 2, Offset: 4}, 5)
	if last.NextCursor != "" {
		t.Errorf("на последней странице курсора нет, получили %q", last.NextCursor)
	}
}

func TestNewOffsetPageEmptyItemsIsArray(t *testing.T) {
	b, err := json.Marshal(NewOffsetPage[int](nil, OffsetParams{Limit: 20}, 0))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"items":[],"limit":20,"total_count":0}` {
		t.Errorf("пустая страница: %s", b)
	}
}
