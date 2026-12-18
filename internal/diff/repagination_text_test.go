package diff

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alberto-cerato/difolio/internal/model"
)

func cleanText(t *testing.T, r DiffResult, _ bool) {
	t.Helper()
	if r.Scorecard.TotalChanges() != 0 {
		t.Errorf("unexpected changes: %+v", r.Scorecard)
	}
	for _, s := range r.Spreads {
		if s.Summary.HasChanges() || len(s.Connectors) > 0 {
			t.Errorf("unexpected marks: %+v", s.Summary)
		}
	}
}

func TestCompare_RepaginationText(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b []string
	}{
		{"short tail", []string{numbered(0, 75), numbered(75, 2)}, []string{numbered(0, 77)}},
		{"list", []string{numbered(0, 148)}, []string{numbered(0, 83), numbered(83, 1), numbered(84, 64)}},
		{"merge", []string{"first two", "middle three words", "last"}, []string{"first two middle three words last"}},
		{"soft", []string{"this investi\u00ad\ngation ends"}, []string{"this investigation ends"}},
		{"standalone compound", []string{"well-\nknown"}, []string{"well-known"}},
		{"compound", []string{"this well-\nknown test"}, []string{"this well-known test"}},
		{"corroborated", []string{"this investigation ends", "this investi-\ngation ends"}, []string{"this investigation ends", "this investigation ends"}},
	} {
		t.Run(tc.name, func(t *testing.T) { compareBoth(t, partition(tc.a), partition(tc.b), cleanText) })
	}
	t.Run("section header extended over one more page", func(t *testing.T) {
		a := partition([]string{numbered(0, 40), numbered(40, 8)}, []string{numbered(48, 50)})
		b := partition([]string{numbered(0, 40)}, []string{numbered(40, 8)}, []string{numbered(48, 50)})
		for _, d := range []model.Document{a, b} {
			for i := range d.Pages {
				p := &d.Pages[i]
				label := "Field methods"
				if i == len(d.Pages)-1 {
					label = "Findings"
				}
				p.Blocks = append([]model.TextBlock{makeBlock("h", i+1, 0, 35, label)}, p.Blocks...)
			}
		}
		compareBoth(t, a, b, cleanText)
	})
	t.Run("columns", func(t *testing.T) {
		a := partition([]string{"left column here", "right column here"})
		b := partition([]string{"left", "column here", "right column", "here"})
		a.Pages[0].Blocks[1].ColumnIndex = 1
		for i := 2; i < 4; i++ {
			b.Pages[0].Blocks[i].ColumnIndex = 1
		}
		compareBoth(t, a, b, cleanText)
	})
	t.Run("cross page join", func(t *testing.T) {
		start, end := numbered(0, 20), numbered(50, 20)
		compareBoth(t, partition([]string{start, "this investi\u00ad"}, []string{"gation ends", end}), partition([]string{start}, []string{"this investigation ends", end}), cleanText)
	})
	t.Run("two page furniture and note", func(t *testing.T) {
		doc := func(move bool) model.Document {
			d := partition([]string{numbered(0, 20)}, []string{numbered(30, 20)})
			for i := range d.Pages {
				p := &d.Pages[i]
				p.Blocks = append([]model.TextBlock{makeBlock("h", i+1, 0, 35, "Running heading")}, p.Blocks...)
				if i == 0 {
					p.Blocks = append(p.Blocks, makeBlock("b", 1, 2, 240, "a numbered table value", "3"))
				}
				if (i == 1) == move {
					call := makeBlock("c", i+1, 3, 300, "7")
					call.Lines[0].FontSize = 8
					p.Blocks = append(p.Blocks, call, makeBlock("b", i+1, 4, 320, "existing note reference"))
				}
				if i == 1 {
					p.Blocks = append(p.Blocks, makeBlock("b", 2, 5, 390, "more prose follows this note callout"))
				}
				if (i == 1) == move {
					note := makeBlock("n", i+1, 6, 690, "7 Short note", "ends here")
					for j := range note.Lines {
						note.Lines[j].FontSize = 9
					}
					p.Blocks = append(p.Blocks, note)
				}
				p.Blocks = append(p.Blocks, makeBlock("f", i+1, 7, 760, fmt.Sprintf("Page %d", i+1)))
			}
			return d
		}
		a, b := doc(false), doc(true)
		b.Pages[1].Blocks[1], b.Pages[1].Blocks[2], b.Pages[1].Blocks[3] = b.Pages[1].Blocks[2], b.Pages[1].Blocks[3], b.Pages[1].Blocks[1]
		compareBoth(t, a, b, cleanText)
	})
	t.Run("only changed words", func(t *testing.T) {
		a := partition([]string{"first part", "old last part"})
		b := partition([]string{"first part new last part"})
		compareBoth(t, a, b, func(t *testing.T, r DiffResult, rev bool) {
			if r.Scorecard != (Scorecard{Modifications: 1}) {
				t.Fatalf("unexpected score %+v", r.Scorecard)
			}
			m := r.Spreads[0].Modifications[0]
			l, rr := a.Pages[0].Blocks[1].Words()[0].BBox, b.Pages[0].Blocks[0].Words()[2].BBox
			if rev {
				l, rr = rr, l
			}
			if len(m.LeftMicroDeletions) != 1 || m.LeftMicroDeletions[0] != l || len(m.RightMicroAdditions) != 1 || m.RightMicroAdditions[0] != rr {
				t.Fatalf("wrong projection: %+v", m)
			}
		})
	})
}

func TestCompare_RepaginationRecovery(t *testing.T) {
	repeat := strings.TrimSpace(strings.Repeat("same five words repeat here ", 120))
	for _, n := range []int{200, 1000} {
		for _, interior := range []bool{false, true} {
			t.Run(fmt.Sprintf("insert%d/interior=%t", n, interior), func(t *testing.T) {
				a, b := "end", "end"
				if interior {
					a, b = "old", "new"
				}
				before := partition([]string{"start " + repeat + " " + a})
				after := partition([]string{"start " + numbered(0, n), repeat + " " + b})
				compareBoth(t, before, after, func(t *testing.T, r DiffResult, rev bool) {
					s := r.Spreads[0]
					want := Scorecard{Additions: 1}
					if rev {
						want = Scorecard{Deletions: 1}
					}
					if interior {
						want.Modifications = 1
					}
					if r.Scorecard != want {
						t.Fatalf("score %+v want %+v", r.Scorecard, want)
					}
					var boxes []model.Rect
					if rev {
						boxes = s.Deletions[0].LeftBoxes
					} else {
						boxes = s.Additions[0].Boxes
					}
					for _, box := range boxes {
						if box.Y != 110 || box.X <= 72 {
							t.Fatal("marked unchanged text", box)
						}
					}
					if interior {
						m := s.Modifications[0]
						if len(m.LeftMicroDeletions) != 1 || len(m.RightMicroAdditions) != 1 {
							t.Fatal("lost interior match")
						}
					}
				})
			})
		}
	}
	t.Run("one duplicate removed", func(t *testing.T) {
		p := []string{"same list entry", "same list entry", "same list entry", "same list entry", "same list entry"}
		compareBoth(t, partition(p), partition(p[:4]), func(t *testing.T, r DiffResult, rev bool) {
			if r.Scorecard.TotalChanges() != 1 || (!rev && r.Scorecard.Deletions != 1) || (rev && r.Scorecard.Additions != 1) {
				t.Error(r.Scorecard)
			}
		})
	})
	t.Run("chapter", func(t *testing.T) {
		compareBoth(t, partition([]string{numbered(0, 700)}, []string{numbered(700, 300)}), partition([]string{numbered(0, 300)}, []string{numbered(300, 700)}), cleanText)
	})
	for _, anchored := range []bool{true, false} {
		t.Run(fmt.Sprintf("unrelated/anchors=%v", anchored), func(t *testing.T) {
			doc := func(start int) model.Document {
				blocks := []string{numbered(start, 600)}
				if anchored {
					blocks = []string{"unchanged first section of the document", blocks[0], "unchanged final section of the document"}
				}
				return partition(blocks)
			}
			compareBoth(t, doc(0), doc(900), func(t *testing.T, r DiffResult, _ bool) {
				s := r.Spreads[0]
				if len(s.Additions) != 1 || len(s.Deletions) != 1 {
					t.Fatalf("unexpected matches: %+v", s.Summary)
				}
				for _, b := range s.Additions[0].Boxes {
					if anchored && b.Y != 150 {
						t.Error("marked neighboring section")
					}
				}
			})
		})
	}
}
