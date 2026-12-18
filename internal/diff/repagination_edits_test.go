package diff

import (
	"github.com/alberto-cerato/difolio/internal/model"
	"testing"
)

func marked(s SpreadDiff) (left, right []model.Rect) {
	for _, m := range s.Modifications {
		left = append(left, m.LeftMicroDeletions...)
		right = append(right, m.RightMicroAdditions...)
	}
	for _, d := range s.Deletions {
		left = append(left, d.LeftBoxes...)
	}
	for _, a := range s.Additions {
		right = append(right, a.Boxes...)
	}
	return
}
func TestCompare_RepaginationEdits(t *testing.T) {
	a := partition([]string{"Observations and notes .... 5", "Appendix .... 23", "Next we sampled the field.", "There were 15 samples [1].", "[1] Conditions were wet throughout."})
	b := partition([]string{"Measurements and notes .... 5", "Appendix .... 24", "Next, we sampled the field.", "There were 16 samples [1].", "[1] Conditions were dry throughout."})
	for _, doc := range []model.Document{a, b} {
		doc.Pages[0].Blocks[4].Lines[0].FontSize = 9
	}
	compareBoth(t, a, b, func(t *testing.T, r DiffResult, rev bool) {
		l, rr := marked(r.Spreads[0])
		if rev {
			l, rr = rr, l
		}
		for i, boxes := range [][]model.Rect{l, rr} {
			if len(boxes) != 5 {
				t.Fatal(boxes)
			}
			doc := []model.Document{a, b}[i]
			want := map[model.Rect]bool{}
			for k, j := range []int{0, 2, 0, 2, 3} {
				want[doc.Pages[0].Blocks[k].Words()[j].BBox] = true
			}
			for _, box := range boxes {
				if !want[box] {
					t.Error("unexpected mark", box)
				}
				delete(want, box)
			}
		}
	})
	for _, tc := range []struct {
		name, old, new string
		count          int
	}{
		{"decimal", "value 1.5 units", "value 1,5 units", 1}, {"case", "one Paris trip", "one paris trip", 1}, {"lexical", "please re-sign this", "please resign this", 1}, {"ambiguous", "please re-\nsign this", "please resign this", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compareBoth(t, partition([]string{tc.old}), partition([]string{tc.new}), func(t *testing.T, r DiffResult, rev bool) {
				l, rr := marked(r.Spreads[0])
				if rev {
					l, rr = rr, l
				}
				if len(l) != tc.count || len(rr) != 1 {
					t.Error(l, rr)
				}
			})
		})
	}
	t.Run("duplicate", func(t *testing.T) {
		compareBoth(t, partition([]string{"list starts", "item", "list ends"}), partition([]string{"list starts", "item", "item", "list ends"}), func(t *testing.T, r DiffResult, rev bool) {
			l, rr := marked(r.Spreads[0])
			if rev {
				l, rr = rr, l
			}
			if len(l) != 0 || len(rr) != 1 {
				t.Error(l, rr)
			}
		})
	})
	t.Run("running lines", func(t *testing.T) {
		doc := func(label, folio string) model.Document {
			d := partition([]string{}, []string{})
			for i := range d.Pages {
				p := &d.Pages[i]
				p.Blocks = []model.TextBlock{makeBlock("h", i+1, 0, 32, label+" report"), makeBlock("b", i+1, 1, 145, numbered(i*20, 20)), makeBlock("f", i+1, 2, 756, "Page 1 of "+folio)}
			}
			return d
		}
		x, y := doc("Original", "3"), doc("Edited", "4")
		compareBoth(t, x, y, func(t *testing.T, r DiffResult, _ bool) {
			for _, s := range r.Spreads {
				l, rr := marked(s)
				if len(l) != 2 || len(rr) != 2 || l[0].Y != 32 || l[1].Y != 756 {
					t.Error(l, rr)
				}
			}
		})
		for _, height := range []float64{0, 510} {
			x, y = doc("Original", "3"), doc("Original", "3")
			y.Pages[1].Blocks = y.Pages[1].Blocks[:2]
			if height > 0 {
				y.Pages[1].Blocks = append(y.Pages[1].Blocks, makeBlock("f", 2, 2, height, "changed"))
			}
			compareBoth(t, x, y, func(t *testing.T, r DiffResult, rev bool) {
				l, rr := marked(r.Spreads[1])
				if rev {
					l, rr = rr, l
				}
				if len(l) != 4 || len(rr) > 1 || l[0].Y != 756 {
					t.Error(l, rr)
				}
			})
		}
	})
	t.Run("note tail", func(t *testing.T) {
		doc := func(word string) model.Document {
			d := partition([]string{"prose [1] here", "[1] Note begins\nends " + word})
			for i := range d.Pages[0].Blocks[1].Lines {
				d.Pages[0].Blocks[1].Lines[i].FontSize = 9
			}
			return d
		}
		compareBoth(t, doc("before"), doc("after"), func(t *testing.T, r DiffResult, _ bool) {
			l, rr := marked(r.Spreads[0])
			if len(l) != 1 || len(rr) != 1 || l[0].Y <= 150 {
				t.Error(l, rr)
			}
		})
	})
	t.Run("isolated replacement block on continuation", func(t *testing.T) {
		lead := numbered(0, 40)
		compareBoth(t, partition([]string{lead, "the first old observation ends"}), partition([]string{lead}, []string{"the first", "new", "observation ends"}), func(t *testing.T, r DiffResult, _ bool) {
			if r.Spreads[1].Kind != SpreadOverflow || r.Scorecard.Modifications != 2 {
				t.Error(r.Spreads[1].Summary)
			}
		})
	})
	t.Run("adjacent unrelated gap", func(t *testing.T) {
		lead := numbered(0, 40)
		compareBoth(t, partition([]string{lead, "discard the unrelated remaining sentence"}), partition([]string{lead}, []string{"Start the independent chapter here"}), func(t *testing.T, r DiffResult, _ bool) {
			if r.Spreads[1].Kind == SpreadOverflow {
				t.Error("incidental overlap is not a continuation")
			}
		})
	})
	t.Run("reverse ambiguous alignment", func(t *testing.T) {
		a, b := partition([]string{"start alpha beta finish"}), partition([]string{"start beta alpha finish"})
		var oldBox model.Rect
		compareBoth(t, a, b, func(t *testing.T, r DiffResult, reverse bool) {
			l, rr := marked(r.Spreads[0])
			if len(l) != 1 || len(rr) != 1 {
				t.Fatal(l, rr)
			}
			if !reverse {
				oldBox = l[0]
			} else if rr[0] != oldBox {
				t.Error("swapping inputs changed which token was marked")
			}
		})
	})
	t.Run("missing header", func(t *testing.T) {
		a, b := partition([]string{numbered(0, 20)}, []string{numbered(20, 20)}), partition([]string{numbered(0, 20)}, []string{numbered(20, 20)})
		for _, p := range []*model.Page{&a.Pages[0], &a.Pages[1], &b.Pages[0]} {
			p.Blocks = append([]model.TextBlock{makeBlock("h", p.Number, 0, 35, "Running header")}, p.Blocks...)
		}
		compareBoth(t, a, b, func(t *testing.T, r DiffResult, _ bool) {
			if r.Scorecard.TotalChanges() != 1 || r.Spreads[0].Summary.HasChanges() {
				t.Error(r.Scorecard)
			}
		})
	})
	t.Run("cross spread", func(t *testing.T) {
		lead := numbered(0, 40)
		compareBoth(t, partition([]string{lead, "the first old observation ends"}), partition([]string{lead}, []string{"the first new observation ends"}), func(t *testing.T, r DiffResult, rev bool) {
			if r.Scorecard != (Scorecard{Modifications: 2}) || r.Spreads[1].Kind != SpreadOverflow {
				t.Fatal(r.Scorecard)
			}
			for i, s := range r.Spreads {
				l, rr := marked(s)
				if rev {
					l, rr = rr, l
				}
				if len(l) != 1-i || len(rr) != i || len(s.Connectors) > 0 {
					t.Error(l, rr)
				}
			}
		})
	})
}
