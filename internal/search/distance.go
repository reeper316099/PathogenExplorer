package search

// Distance is the "optimal string alignment" variant of Damerau–Levenshtein distance: the
// number of single-character insertions, deletions, substitutions, or swaps of two neighboring
// characters needed to turn a into b. "staphylococus" → "staphylococcus" is 1 (insert c);
// "eschreichia" → "escherichia" is 1 (swap re/er).
//
// The idea (dynamic programming): d[i][j] is the distance between the first i characters of a and
// the first j of b. Each cell is the cheapest of: delete a[i] (d[i-1][j]+1), insert b[j]
// (d[i][j-1]+1), substitute (d[i-1][j-1]+cost), or swap when the last two characters are
// transposed (d[i-2][j-2]+1). Only three rows are kept in memory.
//
// cutoff makes it fast for search: if every cell in a row already exceeds cutoff, the final answer
// must too, so it stops early and returns cutoff+1. Pass a negative cutoff for the exact value.
func Distance(a, b string, cutoff int) int {
	ra, rb := []rune(a), []rune(b)
	if cutoff >= 0 {
		if diff := len(ra) - len(rb); diff > cutoff || -diff > cutoff {
			return cutoff + 1 // lengths alone already need more than cutoff edits
		}
	}
	prev2 := make([]int, len(rb)+1) // row i-2
	prev := make([]int, len(rb)+1)  // row i-1
	cur := make([]int, len(rb)+1)   // row i
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			v := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			rowMin = min(rowMin, v)
		}
		if cutoff >= 0 && rowMin > cutoff {
			return cutoff + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	d := prev[len(rb)]
	if cutoff >= 0 && d > cutoff {
		return cutoff + 1
	}
	return d
}

// MaxEdits is the typo tolerance for a query of n letters: none for very short queries (too many
// false matches), 1 for 4–7 letters, 2 for 8 or more.
func MaxEdits(n int) int {
	switch {
	case n <= 3:
		return 0
	case n <= 7:
		return 1
	default:
		return 2
	}
}
