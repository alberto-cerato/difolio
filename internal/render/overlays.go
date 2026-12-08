package render

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/model"
	"github.com/alberto-cerato/difolio/internal/palette"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// createExtGStates registers deterministic transparency & multiply blend-mode ExtGState
// dictionaries in dst for the active palette.
func createExtGStates(dst *pdfmodel.XRefTable, pal palette.Palette) (map[string]*types.IndirectRef, error) {
	specs := []struct {
		name      string
		blendMode string
		fillAlpha float64
		strkAlpha float64
	}{
		{name: "GSAddFill", blendMode: "Multiply", fillAlpha: pal.AdditionFill.Alpha, strkAlpha: 1.0},
		{name: "GSDelFill", blendMode: "Multiply", fillAlpha: pal.DeletionFill.Alpha, strkAlpha: 1.0},
		{name: "GSModFill", blendMode: "Multiply", fillAlpha: pal.ModificationFill.Alpha, strkAlpha: 1.0},
		{name: "GSConn", blendMode: "Normal", fillAlpha: 1.0, strkAlpha: pal.ConnectorStroke.Alpha},
		{name: "GSShift", blendMode: "Normal", fillAlpha: 1.0, strkAlpha: pal.ShiftStroke.Alpha},
	}

	out := make(map[string]*types.IndirectRef, len(specs))
	for _, sp := range specs {
		d := types.Dict{
			"Type": types.Name("ExtGState"),
			"BM":   types.Name(sp.blendMode),
			"ca":   types.Float(sp.fillAlpha),
			"CA":   types.Float(sp.strkAlpha),
		}
		ref, err := dst.IndRefForNewObject(d)
		if err != nil {
			return nil, fmt.Errorf("register ExtGState %s: %w", sp.name, err)
		}
		out[sp.name] = ref
	}
	return out, nil
}

func drawSpreadOverlays(w *bytes.Buffer, sp diff.SpreadDiff, geom spreadGeometry, pal palette.Palette, opts Options) {
	// 1. Optional shift outlines (--show-shifts) drawn first beneath semantic highlights.
	if opts.ShowShifts {
		for _, sh := range sp.Shifts {
			tr := geom.rightTr
			if sh.Side == diff.SideLeft {
				tr = geom.leftTr
			}
			r := tr.MapRect(sh.BBox)
			if r.IsEmpty() {
				continue
			}
			px, py, pw, ph := model.ToPDFRect(r, geom.canvasH)
			fmt.Fprintf(w, "q /GSShift gs 1 w [2 2] 0 d %.4f %.4f %.4f RG %.3f %.3f %.3f %.3f re S Q\n",
				pal.ShiftStroke.R, pal.ShiftStroke.G, pal.ShiftStroke.B, px, py, pw, ph)
		}
	}

	// 2. Two-tier Modifications (Macro fill + outer margin bars + Micro deletions/additions).
	for _, mod := range sp.Modifications {
		// Macro level (left & right).
		for _, b := range mod.LeftMacroBoxes {
			drawMultiplyRect(w, geom.leftTr.MapRect(b), geom.canvasH, "GSModFill", pal.ModificationFill)
		}
		for _, b := range mod.RightMacroBoxes {
			drawMultiplyRect(w, geom.rightTr.MapRect(b), geom.canvasH, "GSModFill", pal.ModificationFill)
		}
		if !mod.LeftMarginSpan.IsEmpty() {
			drawOuterMarginBar(w, 6.0, geom.leftTr.MapY(mod.LeftMarginSpan.MinY), geom.leftTr.MapY(mod.LeftMarginSpan.MaxY),
				geom.canvasH, pal.ModificationStroke, pal.ModificationMarginDash, "")
		}
		if !mod.RightMarginSpan.IsEmpty() {
			drawOuterMarginBar(w, geom.canvasW-9.0, geom.rightTr.MapY(mod.RightMarginSpan.MinY), geom.rightTr.MapY(mod.RightMarginSpan.MaxY),
				geom.canvasH, pal.ModificationStroke, pal.ModificationMarginDash, "")
		}

		// Micro level: left removed words (Deletion fill + 1pt strikethrough).
		for _, b := range mod.LeftMicroDeletions {
			r := geom.leftTr.MapRect(b)
			drawMultiplyRect(w, r, geom.canvasH, "GSDelFill", pal.DeletionFill)
			drawStrikethrough(w, r, geom.canvasH, pal.DeletionStroke)
		}
		// Micro level: right replacement words (Addition fill + 1pt bottom underline).
		for _, b := range mod.RightMicroAdditions {
			r := geom.rightTr.MapRect(b)
			drawMultiplyRect(w, r, geom.canvasH, "GSAddFill", pal.AdditionFill)
			drawUnderline(w, r, geom.canvasH, pal.AdditionStroke)
		}
	}

	// 3. Additions (right page only).
	for _, add := range sp.Additions {
		for _, b := range add.Boxes {
			r := geom.rightTr.MapRect(b)
			drawMultiplyRect(w, r, geom.canvasH, "GSAddFill", pal.AdditionFill)
			if pal.AdditionUnderline {
				drawUnderline(w, r, geom.canvasH, pal.AdditionStroke)
			}
		}
		if !add.MarginSpan.IsEmpty() {
			drawOuterMarginBar(w, geom.canvasW-9.0, geom.rightTr.MapY(add.MarginSpan.MinY), geom.rightTr.MapY(add.MarginSpan.MaxY),
				geom.canvasH, pal.AdditionStroke, 0, pal.AdditionMarginGlyph)
		}
	}

	// 4. Deletions (left page fill + strikethrough + left margin bar; right page hairline + caret).
	for _, del := range sp.Deletions {
		for _, b := range del.LeftBoxes {
			r := geom.leftTr.MapRect(b)
			drawMultiplyRect(w, r, geom.canvasH, "GSDelFill", pal.DeletionFill)
			drawStrikethrough(w, r, geom.canvasH, pal.DeletionStroke)
		}
		if !del.LeftMarginSpan.IsEmpty() {
			drawOuterMarginBar(w, 6.0, geom.leftTr.MapY(del.LeftMarginSpan.MinY), geom.leftTr.MapY(del.LeftMarginSpan.MaxY),
				geom.canvasH, pal.DeletionStroke, 0, pal.DeletionMarginGlyph)
		}
		if del.HasRightTarget {
			targetTopY := geom.rightTr.MapY(del.RightTargetY)
			pdfY := model.ToPDFY(targetTopY, geom.canvasH)
			xStart := geom.gutterX + geom.gutterW + 10.0
			xEnd := geom.canvasW - 18.0
			drawDeletionHairlineAndCaret(w, xStart, xEnd, pdfY, pal.DeletionStroke)
		}
	}

	// 5. Visual Asset Diffs (dashed/dotted bounding box + compact corner pill badge).
	for _, ac := range sp.AssetChanges {
		if ac.LeftBBox != nil {
			r := geom.leftTr.MapRect(*ac.LeftBBox)
			drawAssetBoxAndBadge(w, r, geom.canvasH, ac.Badge, pal)
		}
		if ac.RightBBox != nil {
			r := geom.rightTr.MapRect(*ac.RightBBox)
			drawAssetBoxAndBadge(w, r, geom.canvasH, ac.Badge, pal)
		}
	}

	// 6. Gutter Connectors (low-opacity cubic Bézier splines across central gutter).
	if !opts.NoConnectors {
		x0 := geom.gutterX + 1.0
		x3 := geom.gutterX + geom.gutterW - 1.0
		cx1 := geom.gutterX + geom.gutterW*0.35
		cx2 := geom.gutterX + geom.gutterW*0.65
		for _, conn := range sp.Connectors {
			y0 := model.ToPDFY(geom.leftTr.MapY(conn.LeftY), geom.canvasH)
			y3 := model.ToPDFY(geom.rightTr.MapY(conn.RightY), geom.canvasH)
			fmt.Fprintf(w, "q /GSConn gs 1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f %.3f %.3f %.3f %.3f c S Q\n",
				pal.ConnectorStroke.R, pal.ConnectorStroke.G, pal.ConnectorStroke.B,
				x0, y0, cx1, y0, cx2, y3, x3, y3)
		}
	}
}

func drawMultiplyRect(w *bytes.Buffer, r model.Rect, canvasH float64, gsName string, col palette.Color) {
	if r.IsEmpty() {
		return
	}
	px, py, pw, ph := model.ToPDFRect(r, canvasH)
	fmt.Fprintf(w, "q /%s gs %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f Q\n",
		gsName, col.R, col.G, col.B, px, py, pw, ph)
}

func drawStrikethrough(w *bytes.Buffer, r model.Rect, canvasH float64, col palette.Color) {
	if r.IsEmpty() {
		return
	}
	midY := model.ToPDFY(r.Center().Y, canvasH)
	fmt.Fprintf(w, "q 1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
		col.R, col.G, col.B, r.X, midY, r.Right(), midY)
}

func drawUnderline(w *bytes.Buffer, r model.Rect, canvasH float64, col palette.Color) {
	if r.IsEmpty() {
		return
	}
	botY := model.ToPDFY(r.Bottom(), canvasH)
	fmt.Fprintf(w, "q 1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
		col.R, col.G, col.B, r.X, botY, r.Right(), botY)
}

func drawOuterMarginBar(w *bytes.Buffer, x, minTopY, maxTopY, canvasH float64, col palette.Color, dashLen float64, glyph string) {
	if maxTopY <= minTopY {
		maxTopY = minTopY + 10.0
	}
	yTop := model.ToPDFY(minTopY, canvasH)
	yBot := model.ToPDFY(maxTopY, canvasH)
	h := yTop - yBot
	if h < 4 {
		h = 4
		yBot = yTop - h
	}
	if dashLen > 0 {
		// Colorblind macro modification: 3pt-wide dashed vertical bar.
		fmt.Fprintf(w, "q 3 w [%.1f %.1f] 0 d %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
			dashLen, dashLen, col.R, col.G, col.B, x+1.5, yBot, x+1.5, yTop)
	} else {
		fmt.Fprintf(w, "q %.4f %.4f %.4f rg %.3f %.3f 3 %.3f re f Q\n",
			col.R, col.G, col.B, x, yBot, h)
	}
	if glyph != "" {
		midY := (yTop+yBot)/2.0 - 3.0
		gx := x + 4.5
		if x > 100 {
			gx = x - 8.5
		}
		fmt.Fprintf(w, "q BT /F2 9 Tf %.4f %.4f %.4f rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
			col.R, col.G, col.B, gx, midY, escapePDFText(glyph))
	}
}

func drawDeletionHairlineAndCaret(w *bytes.Buffer, xStart, xEnd, pdfY float64, col palette.Color) {
	if xEnd <= xStart+6 {
		return
	}
	// Inward-pointing caret (▸) at xStart + 1pt horizontal hairline across the target page.
	fmt.Fprintf(w, "q %.4f %.4f %.4f rg %.3f %.3f m %.3f %.3f l %.3f %.3f l f ",
		col.R, col.G, col.B,
		xStart, pdfY+3.0, xStart+5.0, pdfY, xStart, pdfY-3.0)
	fmt.Fprintf(w, "1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
		col.R, col.G, col.B, xStart+5.0, pdfY, xEnd, pdfY)
}

func drawAssetBoxAndBadge(w *bytes.Buffer, r model.Rect, canvasH float64, badge string, pal palette.Palette) {
	if r.IsEmpty() {
		return
	}
	px, py, pw, ph := model.ToPDFRect(r, canvasH)
	dash := formatDash(pal.AssetDashPattern)
	fmt.Fprintf(w, "q 1.5 w %s %.4f %.4f %.4f RG %.3f %.3f %.3f %.3f re S Q\n",
		dash, pal.AssetStroke.R, pal.AssetStroke.G, pal.AssetStroke.B, px, py, pw, ph)

	if badge == "" {
		return
	}
	// Compact corner pill badge anchored at the top-left of the asset box.
	badgeH := 13.0
	badgeW := math.Max(58.0, float64(len(badge))*5.2+10.0)
	bx := px
	by := py + ph - badgeH
	if by < 0 {
		by = 0
	}
	fmt.Fprintf(w, "q %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f ",
		pal.AssetStroke.R, pal.AssetStroke.G, pal.AssetStroke.B, bx, by, badgeW, badgeH)
	fmt.Fprintf(w, "BT /F2 7.5 Tf 1 1 1 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		bx+5.0, by+3.5, escapePDFText(badge))
}

func formatDash(pattern []float64) string {
	if len(pattern) == 0 {
		return "[4 3] 0 d"
	}
	parts := make([]string, len(pattern))
	for i, v := range pattern {
		parts[i] = fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("[%s] 0 d", strings.Join(parts, " "))
}

func escapePDFText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7E {
			b.WriteByte(' ')
			continue
		}
		switch c {
		case '\\', '(', ')':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
