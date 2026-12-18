package diff

import (
	"github.com/alberto-cerato/difolio/internal/model"
	"testing"
)

func TestCompare_RepaginationGaps(t *testing.T) {
	lead, tail := numbered(0, 40), numbered(40, 8)
	for _, tc := range []struct {
		name               string
		gap                []string
		structural, edited bool
	}{
		{"overflow", []string{tail}, false, false}, {"local", []string{numbered(40, 3) + " changed " + numbered(44, 4)}, false, true},
		{"mixed", []string{tail, "Appendix", "Entirely different new subject"}, true, true}, {"blank", nil, true, false}, {"independent", []string{"Entirely different new subject"}, true, true}, {"copied", []string{lead}, true, true}, {"asset", nil, true, true}, {"furniture", []string{"Page 2"}, true, false}, {"ambiguous", []string{"word1"}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := partition([]string{lead, tail}), partition([]string{lead}, tc.gap)
			if tc.structural && tc.name != "mixed" {
				a = partition([]string{lead})
			}
			if tc.name == "asset" {
				b.Pages[1].Assets = []model.VisualAsset{{Kind: model.AssetRasterImage, VisualDigest: "image", BBox: model.Rect{X: 10, Y: 10, Width: 20, Height: 20}}}
			}
			if tc.name == "furniture" {
				b.Pages[1].Blocks[0] = makeBlock("f", 2, 0, 760, "Page 2")
				for _, p := range []*model.Page{&a.Pages[0], &b.Pages[0]} {
					p.Blocks = append(p.Blocks, makeBlock("f", 1, 1, 760, "Page 1"))
				}
			}
			compareBoth(t, a, b, func(t *testing.T, r DiffResult, rev bool) {
				if len(r.Spreads) != 2 {
					t.Fatal(len(r.Spreads))
				}
				var gap SpreadDiff
				old, newN := 0, 0
				for _, s := range r.Spreads {
					if s.OldPage != nil {
						old++
						if old != s.OldPage.Number {
							t.Fatal("old order")
						}
					}
					if s.NewPage != nil {
						newN++
						if newN != s.NewPage.Number {
							t.Fatal("new order")
						}
					}
					if s.NewPage == nil || s.OldPage == nil {
						gap = s
					}
				}
				if old+newN != 3 || gap.SpreadIndex == 0 {
					t.Fatal("lost page")
				}
				kind := SpreadPageAdded
				if rev {
					kind = SpreadPageDeleted
				}
				if (gap.Kind == kind) != tc.structural || gap.Summary.HasChanges() != (tc.structural || tc.edited) {
					t.Fatalf("unexpected gap %+v", gap.Summary)
				}
				if tc.name == "overflow" {
					cleanText(t, r, rev)
					if !rev && len(gap.Shifts) == 0 {
						t.Fatal("missing shift")
					}
					x, y := a, b
					if rev {
						x, y = y, x
					}
					sub, err := Compare(x, y, Options{PageRange: NewPageSet([]int{gap.SpreadIndex})})
					if err != nil || len(sub.Spreads) != 1 || sub.Scorecard.TotalChanges() != 0 {
						t.Fatal(err, sub.Scorecard)
					}
				}
				if tc.name == "blank" && r.Scorecard.TotalChanges() != 1 {
					t.Fatal("blank count", r.Scorecard)
				}
				if tc.name == "asset" && r.Scorecard.VisualAssetChanges != 1 {
					t.Fatal("asset count", r.Scorecard)
				}
			})
		})
	}
	t.Run("consecutive and short tail", func(t *testing.T) {
		compareBoth(t, partition([]string{numbered(0, 60)}), partition([]string{numbered(0, 40)}, []string{numbered(40, 19)}, []string{"word59"}), cleanText)
	})
}
