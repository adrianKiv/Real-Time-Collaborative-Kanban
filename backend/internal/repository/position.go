package repository

// Fractional indexing keeps the UI cheap (one row update per drag), but every
// midpoint halves the gap: after ~50 inserts between the same two neighbours
// float64 can no longer tell them apart. These helpers detect that state and
// renumber the affected list with clean 1000-steps.
const (
	positionStep   = 1000.0
	positionMinGap = 1e-6
)

// needsRebalance reports whether two neighbours are too close to keep
// inserting between them (equal positions score 0 and also fail).
func needsRebalance(positions []float64) bool {
	for i := 1; i < len(positions); i++ {
		if positions[i]-positions[i-1] < positionMinGap {
			return true
		}
	}
	return false
}

// rebalancedPositions returns 1000, 2000, 3000, … for n items in current order.
func rebalancedPositions(n int) []float64 {
	positions := make([]float64, n)
	for i := range positions {
		positions[i] = float64(i+1) * positionStep
	}
	return positions
}
