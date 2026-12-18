package domain

import "testing"

func TestParseTaskReaction(t *testing.T) {
	s := func(v string) *string { return &v }
	for _, c := range []struct {
		in      *string
		want    Reaction
		wantErr bool
	}{
		{nil, ReactionNone, false},
		{s(""), ReactionNone, false},
		{s("like"), ReactionLike, false},
		{s("dislike"), ReactionDislike, false},
		{s("meh"), ReactionNone, true},
	} {
		got, err := ParseReaction(c.in)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("ParseReaction(%v) = %q, %v", c.in, got, err)
		}
	}
}

func TestTierLevel(t *testing.T) {
	i := func(v int) *int { return &v }
	if l := TierLevel(i(10), nil); *l != 0 {
		t.Errorf("10 кю = %d, ожидали 0", *l)
	}
	if l := TierLevel(i(1), nil); *l != 9 {
		t.Errorf("1 кю = %d, ожидали 9", *l)
	}
	if l := TierLevel(nil, i(1)); *l != 10 {
		t.Errorf("1 дан = %d, ожидали 10", *l)
	}
	if TierLevel(nil, nil) != nil {
		t.Error("без тира уровня нет")
	}
}
