// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestTopLabelCounts(t *testing.T) {
	counts := map[string]int{"a": 3, "b": 5, "c": 5, "d": 1}
	got := topLabelCounts(counts, 2)
	if len(got) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(got))
	}
	// Ties broken alphabetically: b and c both 5, b first.
	if got[0].Label != "b" || got[0].Count != 5 {
		t.Errorf("expected b=5 first, got %+v", got[0])
	}
	if got[1].Label != "c" || got[1].Count != 5 {
		t.Errorf("expected c=5 second, got %+v", got[1])
	}
}

func TestTopLabelCountsNoLimit(t *testing.T) {
	counts := map[string]int{"a": 1, "b": 2}
	got := topLabelCounts(counts, 0)
	if len(got) != 2 {
		t.Fatalf("limit 0 should return all, got %d", len(got))
	}
}

func TestRoundTo(t *testing.T) {
	tests := []struct {
		in     float64
		places int
		want   float64
	}{
		{3.14159, 2, 3.14},
		{3.145, 2, 3.15},
		{4.0, 2, 4.0},
		{0.6666, 3, 0.667},
	}
	for _, tc := range tests {
		if got := roundTo(tc.in, tc.places); got != tc.want {
			t.Errorf("roundTo(%v, %d) = %v, want %v", tc.in, tc.places, got, tc.want)
		}
	}
}
