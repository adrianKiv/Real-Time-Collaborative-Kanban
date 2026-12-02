package repository

import (
	"math"
	"testing"
)

func TestNeedsRebalance(t *testing.T) {
	cases := []struct {
		name      string
		positions []float64
		want      bool
	}{
		{"empty", nil, false},
		{"single", []float64{1000}, false},
		{"normal steps", []float64{1000, 2000, 3000}, false},
		{"half gap", []float64{1000, 1500}, false},
		{"gap below threshold", []float64{1000, 1000 + positionMinGap/2}, true},
		{"equal neighbours", []float64{1000, 1000}, true},
		{"out of order", []float64{2000, 1000}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsRebalance(tc.positions); got != tc.want {
				t.Fatalf("needsRebalance(%v) = %v, want %v", tc.positions, got, tc.want)
			}
		})
	}
}

func TestRebalancedPositions(t *testing.T) {
	got := rebalancedPositions(4)
	want := []float64{1000, 2000, 3000, 4000}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("position %d = %v, want %v", i, got[i], want[i])
		}
	}
}

// TestMidpointInsertsKeepOrdering mirrors what the Move transaction does: every
// insert goes between the first two cards, and whenever the gap collapses the
// whole column is renumbered. 100 inserts must stay strictly ordered and unique.
func TestMidpointInsertsKeepOrdering(t *testing.T) {
	positions := []float64{1000, 2000}

	for i := 0; i < 100; i++ {
		mid := (positions[0] + positions[1]) / 2

		// Insert right after the first card.
		next := make([]float64, 0, len(positions)+1)
		next = append(next, positions[0], mid)
		next = append(next, positions[1:]...)
		positions = next

		if needsRebalance(positions) {
			positions = rebalancedPositions(len(positions))
		}

		for j := 1; j < len(positions); j++ {
			if positions[j] <= positions[j-1] {
				t.Fatalf("insert %d: positions not increasing at %d: %v", i, j, positions[j-1:j+1])
			}
			if math.Abs(positions[j]-positions[j-1]) < positionMinGap {
				t.Fatalf("insert %d: gap at %d below threshold: %v", i, j, positions[j]-positions[j-1])
			}
		}
	}

	if len(positions) != 102 {
		t.Fatalf("len = %d, want 102", len(positions))
	}
}

// Appending to the bottom (the common case) must never trigger a rewrite.
func TestAppendNeverRebalances(t *testing.T) {
	positions := make([]float64, 0, 100)
	positions = append(positions, 1000)
	for i := 1; i < 100; i++ {
		positions = append(positions, positions[i-1]+positionStep)
	}
	if needsRebalance(positions) {
		t.Fatal("100 appends should not need a rebalance")
	}
}
