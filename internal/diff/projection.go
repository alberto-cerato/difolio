package diff

import "github.com/alberto-cerato/difolio/internal/model"

type projection struct {
	spreads   []SpreadDiff
	anchors   [][]yAnchor
	threshold float64
}

// A region never crosses a block or spread. Keep the precise word boxes
// separate from line geometry used to route optional connectors.
type region struct {
	source       occurrence
	boxes, lines []model.Rect
	bounds       model.Rect
	last         *model.TextLine
}

func (r *region) add(o occurrence) {
	if !o.drawable() {
		return
	}
	r.boxes = append(r.boxes, o.word.BBox)
	r.bounds = r.bounds.Union(o.word.BBox)
	if r.last != o.line {
		r.lines = append(r.lines, o.line.BBox)
		r.last = o.line
	}
}
func (r *region) span() model.YRange { return model.YRange{MinY: r.bounds.Y, MaxY: r.bounds.Bottom()} }

func (p projection) project(c correspondence) {
	// Group substitutions in the same pair of source blocks, even when
	// separated by unchanged words. Never pair two wholly unrelated blocks.
	type edit struct{ left, right region }
	var edits []*edit
	groups := make(map[blockPair]*edit)
	group := func(key blockPair) *edit {
		if groups[key] == nil {
			g := &edit{}
			groups[key] = g
			edits = append(edits, g)
		}
		return groups[key]
	}
	for i := 0; i < len(c.old); {
		j := c.forward[i]
		if j >= 0 {
			i++
			continue
		}
		start := i
		for i < len(c.old) && c.forward[i] < 0 {
			i++
		}
		// Use either matched neighbor to find the opposite residual. This also
		// works on a locally recovered run whose outer anchors are reordered.
		lo, hi := 0, len(c.new)
		if start > 0 {
			lo = c.forward[start-1] + 1
		}
		if i < len(c.old) {
			hi = c.forward[i]
		}
		if lo > hi && lo < len(c.new) && c.back[lo] == -1 {
			hi = len(c.new)
		}
		if lo >= hi {
			continue
		}
		if c.back[lo] >= 0 {
			lo = hi
			for lo > 0 && c.back[lo-1] == -1 {
				lo--
			}
		}
		if lo == hi || c.back[lo] != -1 {
			continue
		}
		stop := lo
		for stop < hi && c.back[stop] == -1 {
			stop++
		}
		left, right := c.old[start].first(), c.new[lo].first()
		linked := func(x, y int) bool {
			return x >= 0 && x < len(c.old) && y >= 0 && y < len(c.new) && c.forward[x] == y && (c.old[x].first().block == left.block || c.new[y].first().block == right.block)
		}
		if !linked(start-1, lo-1) && !linked(i, stop) {
			continue
		}
		g := group(blockPair{left.block, right.block})
		for k := start; k < i && c.old[k].first().block == left.block; k++ {
			for _, o := range c.old[k].parts {
				g.left.source = o
				g.left.add(o)
			}
			c.forward[k] = -2
		}
		for k := lo; k < stop && c.new[k].first().block == right.block; k++ {
			for _, o := range c.new[k].parts {
				g.right.source = o
				g.right.add(o)
			}
			c.back[k] = -2
		}
	}
	for _, g := range edits {
		l, r := g.left, g.right
		if len(l.boxes)+len(r.boxes) == 0 {
			continue
		}
		mod := ModificationAnnotation{LeftMacroBoxes: l.lines, LeftMarginSpan: l.span(), LeftMicroDeletions: l.boxes, RightMacroBoxes: r.lines, RightMarginSpan: r.span(), RightMicroAdditions: r.boxes}
		if l.source.spread == r.source.spread {
			sp := &p.spreads[l.source.spread]
			sp.Modifications = append(sp.Modifications, mod)
		} else {
			if len(l.boxes) > 0 {
				sp := &p.spreads[l.source.spread]
				sp.Modifications = append(sp.Modifications, ModificationAnnotation{LeftMacroBoxes: l.lines, LeftMarginSpan: l.span(), LeftMicroDeletions: l.boxes})
			}
			if len(r.boxes) > 0 {
				sp := &p.spreads[r.source.spread]
				sp.Modifications = append(sp.Modifications, ModificationAnnotation{RightMacroBoxes: r.lines, RightMarginSpan: r.span(), RightMicroAdditions: r.boxes})
			}
		}
	}
	p.unpaired(c.old, c.forward, SideLeft)
	p.unpaired(c.new, c.back, SideRight)
	p.movement(c)
}

func (p projection) unpaired(words []token, mates []int, side Side) {
	var r region
	flush := func() {
		if len(r.boxes) == 0 {
			return
		}
		sp := &p.spreads[r.source.spread]
		if side == SideLeft {
			sp.Deletions = append(sp.Deletions, DeletionAnnotation{LeftBoxes: r.boxes, LeftMarginSpan: r.span()})
		} else {
			sp.Additions = append(sp.Additions, RegionAnnotation{Boxes: r.boxes, MarginSpan: r.span()})
		}
		r = region{}
	}
	for i, w := range words {
		if mates[i] != -1 {
			flush()
			continue
		}
		for _, o := range w.parts {
			if o.block != r.source.block {
				flush()
			}
			r.source = o
			r.add(o)
		}
	}
	flush()
}

func (p projection) movement(c correspondence) {
	var last blockPair
	var shift *ShiftAnnotation
	var line *model.TextLine
	for i, j := range c.forward {
		if j < 0 {
			shift = nil
			last = blockPair{}
			continue
		}
		a := c.old[i].first()
		for _, b := range c.new[j].parts {
			if !a.drawable() || !b.drawable() {
				continue
			}
			if a.spread == b.spread && line != a.line {
				p.anchors[a.spread] = append(p.anchors[a.spread], yAnchor{a.line.BBox.Center().Y, b.line.BBox.Center().Y})
				line = a.line
			}
			pair := blockPair{a.block, b.block}
			cross := a.block.PageNumber != b.block.PageNumber
			if last != pair {
				last = pair
				shift = nil
			}
			if !cross && a.word.BBox.DistanceTo(b.word.BBox) <= p.threshold {
				continue
			}
			if shift == nil {
				sp := &p.spreads[b.spread]
				sp.Shifts = append(sp.Shifts, ShiftAnnotation{Side: SideRight, CrossPage: cross, SourcePageNumber: a.block.PageNumber})
				shift = &sp.Shifts[len(sp.Shifts)-1]
			}
			shift.BBox = shift.BBox.Union(b.word.BBox)
		}
	}
}
