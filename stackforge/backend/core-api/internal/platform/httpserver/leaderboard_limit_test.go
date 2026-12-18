package httpserver

import (
	"net/http/httptest"
	"testing"
)

// ?limit= лидерборда: без него и с мусором — страница по умолчанию, больше
// потолка — потолок.
func TestLeaderboardLimitClamped(t *testing.T) {
	cases := map[string]int{
		"":                  defaultLeaderboardLimit,
		"?limit=abc":        defaultLeaderboardLimit,
		"?limit=0":          defaultLeaderboardLimit,
		"?limit=-5":         defaultLeaderboardLimit,
		"?limit=10":         10,
		"?limit=100":        100,
		"?limit=101":        maxLeaderboardLimit,
		"?limit=1000000000": maxLeaderboardLimit,
	}
	for query, want := range cases {
		r := httptest.NewRequest("GET", "/leaderboard/dojo"+query, nil)
		if got := leaderboardLimit(r); got != want {
			t.Errorf("%q: получили %d, ожидали %d", query, got, want)
		}
	}
}
