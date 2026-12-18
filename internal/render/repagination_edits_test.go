package render

import (
	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/palette"
	"github.com/alberto-cerato/difolio/internal/testpdf"
	"strings"
	"testing"
)

func TestRenderPDF_RepaginationEdits(t *testing.T) {
	for _, asset := range []bool{false, true} {
		a, b := testpdf.OverflowPair(!asset, false)
		if asset {
			b.Pages[1].Images = []testpdf.ImageItem{{X: 100, Y: 240, Width: 80, Height: 80, PixelW: 8, PixelH: 8}}
		}
		for _, reverse := range []bool{false, true} {
			path, r := runPipeline(t, a, b, palette.Default(), Options{ShowConnectors: true})
			summary := spreadStream(t, path, 1)
			if r.Spreads[1].Kind != diff.SpreadOverflow || strings.Contains(summary, "p.0") || !strings.Contains(summary, "Spread 2 ") || strings.Contains(summary, " ADDED") || strings.Contains(summary, " DELETED") {
				t.Fatal("wrong overflow label", r.Scorecard)
			}
			if asset {
				if r.Scorecard != (diff.Scorecard{VisualAssetChanges: 1}) || !strings.Contains(summary, "1 asset") {
					t.Fatal(r.Scorecard)
				}
			} else {
				for i := range 2 {
					page := spreadStream(t, path, i+2)
					add, del := "GSAddFill", "GSDelFill"
					if (i == 0) != reverse {
						add, del = del, add
					}
					if strings.Count(page, add) != 1 || strings.Contains(page, del) || strings.Count(page, " 3 12.600 re f Q") != 1 || strings.Contains(page, "GSConn") {
						t.Errorf("unexpected marks or bars %s", page)
					}
				}
			}
			a, b = b, a
		}
	}
}
