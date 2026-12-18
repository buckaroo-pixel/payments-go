package db

import "testing"

func TestLikePatternsEscapesWildcards(t *testing.T) {
	contains, prefix := LikePatterns(`50%_a\b`)
	if contains != `%50\%\_a\\b%` || prefix != `50\%\_a\\b%` {
		t.Fatalf("contains=%q prefix=%q", contains, prefix)
	}
}
