package diff

// A page gap is a placement decision, not proof of an insertion. Inspect
// original matches before local reorder recovery and before filtering pages.
func resolveOverflow(spreads []SpreadDiff, c correspondence) {
	classifyGaps(spreads, SpreadPageAdded, c.new, c.old, c.back)
	classifyGaps(spreads, SpreadPageDeleted, c.old, c.new, c.forward)
}

func classifyGaps(spreads []SpreadDiff, kind SpreadKind, words, other []token, mates []int) {
	for start := 0; start < len(words); {
		idx := words[start].first().spread
		end := start + 1
		for end < len(words) && words[end].first().spread == idx {
			end++
		}
		if spreads[idx].Kind == kind && continues(words, other, mates, start, end) {
			spreads[idx].Kind = SpreadOverflow
		}
		start = end
	}
}

func continues(words, other []token, mates []int, start, end int) bool {
	// A short tail qualifies only when a verified run actually crosses the
	// break. Don't jump over blank sheets or unrelated counterpart passages.
	crosses := func(i int) bool {
		if i <= 0 || i >= len(words) || mates[i-1] < 0 || mates[i] != mates[i-1]+1 {
			return false
		}
		a, b := words[i-1].first(), words[i].first()
		return b.block.PageNumber == a.block.PageNumber+1 && other[mates[i-1]].first().spread == other[mates[i]].first().spread
	}
	if !crosses(start) && !crosses(end) {
		return false
	}
	for i := start; i < end; {
		if mates[i] >= 0 {
			i++
			continue
		}
		lo := i
		for i < end && mates[i] < 0 {
			i++
		}
		// Residuals within a carried block are local. When extraction puts the
		// replacement in a separate block, require the opposite passage to span it.
		left, right := lo > start, i < end
		if left && words[lo-1].first().block == words[i-1].first().block || right && words[lo].first().block == words[i].first().block {
			continue
		}
		if !left || !right || other[mates[lo-1]].first().block != other[mates[i]].first().block || words[lo].first().block != words[i-1].first().block {
			return false
		}
	}
	return true
}
