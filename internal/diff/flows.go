package diff

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/alberto-cerato/difolio/internal/model"
)

// Keep notes in callout order, independently of the changing amount of body
// text between a callout and the foot of the page. Running slots stay local.
type flows struct {
	body, notes []occurrence
	margins     [][2][]occurrence
}

type edgeLine struct {
	line *model.TextLine
	page *model.Page
}

func pageOn(sp *SpreadDiff, side Side) *model.Page {
	if side == SideLeft {
		return sp.OldPage
	}
	return sp.NewPage
}

func collectFlows(spreads []SpreadDiff, side Side, edges map[*model.TextLine]int) flows {
	f := flows{margins: make([][2][]occurrence, len(spreads))}
	for i := range spreads {
		p := pageOn(&spreads[i], side)
		if p == nil {
			continue
		}
		fs := pageMedianFontSize(*p)
		calls := make(map[string]bool)
		inNote := false
		for bi := range p.Blocks {
			b := &p.Blocks[bi]
			for li := range b.Lines {
				l := &b.Lines[li]
				if len(l.Words) == 0 {
					continue
				}
				target := &f.body
				small := fs > 0 && l.FontSize > 0 && l.FontSize < fs*.94
				marker := noteNumber(l.Words[0].Normalized)
				if !small || marker != "" && len(l.Words) == 1 {
					inNote = false
				}
				if small && marker != "" && calls[marker] && len(l.Words) > 1 {
					inNote = true
				}
				if inNote {
					target = &f.notes
				} else if slot, ok := edges[l]; ok {
					target = &f.margins[i][slot]
				} else {
					for _, w := range l.Words {
						if id := noteNumber(w.Normalized); id != "" && (len(l.Words) == 1 || strings.Contains(w.Normalized, "[")) {
							calls[id] = true
						}
					}
				}
				for wi := range l.Words {
					if l.Words[wi].Normalized != "" {
						*target = append(*target, occurrence{i, b, l, &l.Words[wi]})
					}
				}
			}
		}
	}
	return f
}

func noteNumber(s string) string {
	s = strings.Trim(s, "[].()")
	if len(s) == 0 || len(s) > 5 {
		return ""
	}
	if _, err := strconv.ParseUint(s, 10, 32); err != nil {
		return ""
	}
	return s
}

// Only consider isolated outer lines. A bottom paragraph or numeric table
// cell by itself is not evidence of a repeated footer.
func runningLines(spreads []SpreadDiff) map[*model.TextLine]int {
	result := make(map[*model.TextLine]int)
	left := edgeCandidates(spreads, SideLeft, result)
	right := edgeCandidates(spreads, SideRight, result)
	// Repagination can turn a once-only section title into a running
	// header. Propagate confirmed slots only to their paired counterpart.
	for i := range spreads {
		for slot, a := range left[i] {
			b := right[i][slot]
			if a.line == nil || b.line == nil {
				continue
			}
			_, x := result[a.line]
			_, y := result[b.line]
			if x != y && sameSlot(a, b) {
				result[a.line], result[b.line] = slot, slot
			}
		}
	}
	return result
}

func edgeCandidates(spreads []SpreadDiff, side Side, result map[*model.TextLine]int) [][2]edgeLine {
	edges := make([][2]edgeLine, len(spreads))
	var candidates [2][]edgeLine
	for i := range spreads {
		p := pageOn(&spreads[i], side)
		if p == nil || p.Width <= 0 || p.Height <= 0 {
			continue
		}
		var lines []*model.TextLine
		for bi := range p.Blocks {
			for li := range p.Blocks[bi].Lines {
				l := &p.Blocks[bi].Lines[li]
				if len(l.Words) > 0 && !l.BBox.IsEmpty() {
					lines = append(lines, l)
				}
			}
		}
		if len(lines) == 0 {
			continue
		}
		for slot, idx := range []int{0, len(lines) - 1} {
			l := lines[idx]
			y := l.BBox.Center().Y / p.Height
			if slot == 0 && y > .1 || slot == 1 && y < .9 {
				continue
			}
			if len(lines) > 1 {
				near := lines[1]
				if slot == 1 {
					near = lines[len(lines)-2]
				}
				if math.Abs(near.BBox.Center().Y-l.BBox.Center().Y) < 2*l.BBox.Height && math.Abs(l.FontSize-near.FontSize) < 1 {
					continue
				}
			}
			edges[i][slot] = edgeLine{l, p}
			candidates[slot] = append(candidates[slot], edges[i][slot])
		}
	}
	for slot, list := range candidates {
		for i, e := range list {
			// Compare neighbors, including alternate pages for mirrored headers.
			for j := max(0, i-2); j < min(len(list), i+3); j++ {
				if i != j && sameSlot(e, list[j]) {
					result[e.line] = slot
					break
				}
			}
		}
	}
	return edges
}

func sameSlot(a, b edgeLine) bool {
	x, y := a.line.BBox, b.line.BBox
	if math.Abs(x.Y/a.page.Height-y.Y/b.page.Height) > max(x.Height/a.page.Height, y.Height/b.page.Height) {
		return false
	}
	folio := noteNumber(a.line.Text) != "" && noteNumber(b.line.Text) != ""
	if folio {
		av, err := strconv.Atoi(a.line.Text)
		if err != nil {
			return false
		}
		bv, err := strconv.Atoi(b.line.Text)
		if err != nil || bv-av != b.page.Number-a.page.Number {
			return false
		}
	} else if a.line.Text != b.line.Text {
		mask := func(s string) string {
			return strings.Map(func(r rune) rune {
				if unicode.IsDigit(r) {
					return -1
				}
				return r
			}, s)
		}
		if mask(a.line.Text) != mask(b.line.Text) {
			return false
		}
	}
	ax, bx := x.X/a.page.Width, y.X/b.page.Width
	return math.Abs(ax-bx) < .05 || math.Abs(x.Right()/a.page.Width-y.Right()/b.page.Width) < .05 || folio && math.Abs(ax+y.Right()/b.page.Width-1) < .05
}
