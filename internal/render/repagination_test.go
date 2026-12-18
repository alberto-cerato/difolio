package render

import (
	"github.com/alberto-cerato/difolio/internal/extract"
	"github.com/alberto-cerato/difolio/internal/palette"
	"github.com/alberto-cerato/difolio/internal/testpdf"
	"strings"
	"testing"
)

func spreadStream(t *testing.T, path string, n int) string {
	t.Helper()
	pdf, _, err := extract.OpenContext(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	page, _, _, err := pdf.PageDict(t.Context(), n, true)
	if err != nil {
		t.Fatal(err)
	}
	data, err := pdf.PageContent(page, n)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
func TestRenderPDF_Repagination(t *testing.T) {
	for _, section := range []bool{false, true} {
		for _, reverse := range []bool{false, true} {
			old, newDoc := testpdf.OverflowPair(false, section)
			label, form, absent := "PAGE ADDED", "/RightPage Do", "/LeftPage Do"
			if reverse {
				old, newDoc = newDoc, old
				label = "PAGE DELETED"
				form, absent = absent, form
			}
			out, res := runPipeline(t, old, newDoc, palette.Default(), Options{ShowConnectors: true})
			s := res.Spreads[1]
			g := computeSpreadGeometry(s, 30)
			stream := spreadStream(t, out, 3)
			if g.leftSlotW != g.rightSlotW || !strings.Contains(stream, form) || strings.Contains(stream, absent) || strings.Contains(stream, "GSConn") || strings.Contains(stream, label) != section {
				t.Errorf("section=%t reverse=%t: wrong placeholder or form", section, reverse)
			}
			if strings.Contains(spreadStream(t, out, 1), "Spread 2 ") != section {
				t.Error("incorrect index membership")
			}
			if !section && strings.Contains(stream, "/GS") {
				t.Error("unexpected marks on overflow")
			}
			if section && strings.Contains(stream, " 72.000 689.") {
				t.Error("highlighted carried text")
			}
		}
	}
}
