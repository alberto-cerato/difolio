package diff

import (
	"sort"

	"github.com/alberto-cerato/difolio/internal/model"
)

// A correspondence maps each token to its mate or -1. The reverse mapping
// makes one-sided residuals and page-continuation evidence symmetric.
type correspondence struct {
	old, new      []token
	forward, back []int
}

func correspond(a, b []occurrence) correspondence {
	old, newTokens := tokens(a, b), tokens(b, a)
	// Orient ties by content rather than input side, so reversing a comparison
	// cannot change which repeated occurrence receives a mark.
	x, y := old, newTokens
	swap := len(x) > len(y)
	if len(x) == len(y) {
		for i := range x {
			if x[i].key != y[i].key {
				swap = x[i].key > y[i].key
				break
			}
		}
	}
	if swap {
		x, y = y, x
	}
	forward := matchWords(x, y)
	back := make([]int, len(y))
	for j := range back {
		back[j] = -1
	}
	for i, j := range forward {
		if j >= 0 {
			back[j] = i
		}
	}
	if swap {
		forward, back = back, forward
	}
	return correspondence{old, newTokens, forward, back}
}

// A relocated chapter may split a pair of otherwise corresponding passages
// across different anchor intervals. Reconcile only the remaining occurrences
// on each paired spread, never using this pass as evidence for overflow.
func (c correspondence) recoverReordered(spreads []SpreadDiff) {
	type leftovers struct{ old, new []int }
	bySpread := make([]leftovers, len(spreads))
	for i, j := range c.forward {
		if j < 0 {
			k := c.old[i].first().spread
			bySpread[k].old = append(bySpread[k].old, i)
		}
	}
	for j, i := range c.back {
		if i < 0 {
			k := c.new[j].first().spread
			bySpread[k].new = append(bySpread[k].new, j)
		}
	}
	for _, parts := range bySpread {
		if len(parts.old) < 3 || len(parts.new) < 3 {
			continue
		}
		a, b := make([]token, len(parts.old)), make([]token, len(parts.new))
		for i, k := range parts.old {
			a[i] = c.old[k]
		}
		for j, k := range parts.new {
			b[j] = c.new[k]
		}
		matches := matchWords(a, b)
		for i := 0; i < len(matches); {
			j := matches[i]
			if j < 0 {
				i++
				continue
			}
			start := i
			i++
			for i < len(matches) && matches[i] == j+i-start && parts.old[i] == parts.old[i-1]+1 && parts.new[matches[i]] == parts.new[matches[i]-1]+1 {
				i++
			}
			if i-start < 3 {
				continue
			}
			for k := start; k < i; k++ {
				left, right := parts.old[k], parts.new[matches[k]]
				c.forward[left], c.back[right] = right, left
			}
		}
	}
}

func diffTextDocumentWide(spreads []SpreadDiff, threshold float64) {
	edges := runningLines(spreads)
	old, newDoc := collectFlows(spreads, SideLeft, edges), collectFlows(spreads, SideRight, edges)
	body := correspond(old.body, newDoc.body)
	resolveOverflow(spreads, body)
	body.recoverReordered(spreads)
	p := projection{spreads: spreads, anchors: make([][]yAnchor, len(spreads)), threshold: threshold}
	p.project(body)
	p.project(correspond(old.notes, newDoc.notes))
	for i := range spreads {
		// Repeating furniture on an overflow page has no local counterpart.
		if spreads[i].Kind == SpreadOverflow {
			continue
		}
		for slot, left := range old.margins[i] {
			right := newDoc.margins[i][slot]
			if len(left)+len(right) > 0 {
				p.project(correspond(left, right))
			}
		}
	}
	for i := range spreads {
		sp := &spreads[i]
		if sp.Kind != SpreadPaired || len(sp.Deletions) == 0 {
			continue
		}
		anchors := p.anchors[i]
		sort.SliceStable(anchors, func(i, j int) bool { return anchors[i].oldY < anchors[j].oldY })
		for j := range sp.Deletions {
			d := &sp.Deletions[j]
			d.HasRightTarget = true
			d.RightTargetY = interpolateTargetY(d.LeftMarginSpan.Mid(), sp.OldPage.Height, sp.NewPage.Height, anchors)
		}
	}
}

type yAnchor struct{ oldY, newY float64 }

func interpolateTargetY(y, oldH, newH float64, anchors []yAnchor) float64 {
	if newH <= 0 {
		return max(0, y)
	}
	margin := min(16, newH/4)
	target := y
	k := sort.Search(len(anchors), func(i int) bool { return anchors[i].oldY > y })
	switch {
	case len(anchors) == 0:
		if oldH > 0 {
			target = y * newH / oldH
		}
	case k == 0:
		target = y + anchors[0].newY - anchors[0].oldY
	case k == len(anchors):
		a := anchors[k-1]
		target = y + a.newY - a.oldY
	default:
		a, b := anchors[k-1], anchors[k]
		target = a.newY + (y-a.oldY)*(b.newY-a.newY)/(b.oldY-a.oldY)
	}
	return min(newH-margin, max(margin, target))
}

// A block pair identifies a local edit region, not a matching boundary.
type blockPair struct{ left, right *model.TextBlock }
