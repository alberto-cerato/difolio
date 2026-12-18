package render

import (
	"bytes"
	"context"
	"fmt"
	"math"

	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/model"
	"github.com/alberto-cerato/difolio/internal/palette"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type spreadGeometry struct {
	canvasW    float64
	canvasH    float64
	leftSlotW  float64
	rightSlotW float64
	gutterX    float64
	gutterW    float64
	leftTr     model.PageTransform
	rightTr    model.PageTransform
}

func computeSpreadGeometry(sp diff.SpreadDiff, gutterW float64) spreadGeometry {
	if gutterW < 24 || gutterW > 36 {
		gutterW = 30
	}

	leftW, leftH := 612.0, 792.0
	rightW, rightH := 612.0, 792.0

	switch {
	case sp.OldPage != nil && sp.NewPage != nil:
		leftW, leftH = safeDim(sp.OldPage.Width, 612), safeDim(sp.OldPage.Height, 792)
		rightW, rightH = safeDim(sp.NewPage.Width, 612), safeDim(sp.NewPage.Height, 792)
	case sp.OldPage != nil:
		leftW, leftH = safeDim(sp.OldPage.Width, 612), safeDim(sp.OldPage.Height, 792)
		rightW, rightH = leftW, leftH
	case sp.NewPage != nil:
		rightW, rightH = safeDim(sp.NewPage.Width, 612), safeDim(sp.NewPage.Height, 792)
		leftW, leftH = rightW, rightH
	}

	canvasW := leftW + gutterW + rightW
	canvasH := math.Max(leftH, rightH)

	return spreadGeometry{
		canvasW:    canvasW,
		canvasH:    canvasH,
		leftSlotW:  leftW,
		rightSlotW: rightW,
		gutterX:    leftW,
		gutterW:    gutterW,
		leftTr:     model.FitSlot(leftW, leftH, 0, 0, leftW, canvasH),
		rightTr:    model.FitSlot(rightW, rightH, leftW+gutterW, 0, rightW, canvasH),
	}
}

func safeDim(v, fallback float64) float64 {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	return v
}

// buildSpreadPage constructs one double-width comparison spread page in dst and returns its indirect ref.
func buildSpreadPage(
	ctx context.Context,
	dst *pdfmodel.XRefTable,
	pagesRef *types.IndirectRef,
	fontRegRef *types.IndirectRef,
	fontBoldRef *types.IndirectRef,
	extGStates map[string]*types.IndirectRef,
	oldImporter *pageImporter,
	newImporter *pageImporter,
	sp diff.SpreadDiff,
	pal palette.Palette,
	opts Options,
) (*types.IndirectRef, spreadGeometry, error) {
	geom := computeSpreadGeometry(sp, opts.GutterWidth)

	xobjs := types.Dict{}
	var stream bytes.Buffer

	// Fill spread background white so transparent/multiply layers behave identically across viewers.
	fmt.Fprintf(&stream, "q 1 1 1 rg 0 0 %.3f %.3f re f Q\n", geom.canvasW, geom.canvasH)

	// Draw left page or "PAGE ADDED" hatched placeholder.
	if sp.OldPage != nil {
		ref, err := oldImporter.importPageAsForm(ctx, sp.OldPage.Number, *sp.OldPage)
		if err != nil {
			return nil, geom, fmt.Errorf("import old page %d: %w", sp.OldPage.Number, err)
		}
		xobjs["LeftPage"] = *ref
		drawPlacedForm(&stream, "LeftPage", geom.leftTr, geom.canvasH)
	} else if sp.Kind == diff.SpreadPageAdded {
		drawPlaceholderPage(&stream, 0, 0, geom.leftSlotW, geom.canvasH, "PAGE ADDED", pal.AdditionStroke)
	}

	// Draw right page or "PAGE DELETED" hatched placeholder.
	if sp.NewPage != nil {
		ref, err := newImporter.importPageAsForm(ctx, sp.NewPage.Number, *sp.NewPage)
		if err != nil {
			return nil, geom, fmt.Errorf("import new page %d: %w", sp.NewPage.Number, err)
		}
		xobjs["RightPage"] = *ref
		drawPlacedForm(&stream, "RightPage", geom.rightTr, geom.canvasH)
	} else if sp.Kind == diff.SpreadPageDeleted {
		drawPlaceholderPage(&stream, geom.gutterX+geom.gutterW, 0, geom.rightSlotW, geom.canvasH, "PAGE DELETED", pal.DeletionStroke)
	}

	// Draw central gutter divider line (0.5pt, #D0D7DE).
	midX := geom.gutterX + geom.gutterW/2.0
	fmt.Fprintf(&stream, "q 0.5 w %.4f %.4f %.4f RG %.3f 0 m %.3f %.3f l S Q\n",
		pal.DividerStroke.R, pal.DividerStroke.G, pal.DividerStroke.B,
		midX, midX, geom.canvasH)

	// Draw all semantic diff overlays, margin bars, glyphs, badges, shift outlines, and connectors.
	drawSpreadOverlays(&stream, sp, geom, pal, opts)

	contentSD, err := dst.NewStreamDictForBuf(stream.Bytes())
	if err != nil {
		return nil, geom, fmt.Errorf("create spread content stream: %w", err)
	}
	if err := contentSD.Encode(); err != nil {
		return nil, geom, fmt.Errorf("encode spread content stream: %w", err)
	}
	if len(contentSD.Raw) > 0 {
		contentSD.Content = nil
	}
	contentRef, err := dst.IndRefForNewObject(*contentSD)
	if err != nil {
		return nil, geom, fmt.Errorf("register spread content stream: %w", err)
	}

	gsDict := types.Dict{}
	for name, ref := range extGStates {
		gsDict[name] = *ref
	}

	resDict := types.Dict{
		"Font": types.Dict{
			"F1": *fontRegRef,
			"F2": *fontBoldRef,
		},
		"ExtGState": gsDict,
	}
	if len(xobjs) > 0 {
		resDict["XObject"] = xobjs
	}

	pageDict := types.Dict{
		"Type":      types.Name("Page"),
		"Parent":    *pagesRef,
		"MediaBox":  types.Array{types.Float(0), types.Float(0), types.Float(geom.canvasW), types.Float(geom.canvasH)},
		"Resources": resDict,
		"Contents":  *contentRef,
	}
	pageRef, err := dst.IndRefForNewObject(pageDict)
	if err != nil {
		return nil, geom, fmt.Errorf("register spread page %d: %w", sp.SpreadIndex, err)
	}
	return pageRef, geom, nil
}

func drawPlacedForm(w *bytes.Buffer, name string, tr model.PageTransform, canvasH float64) {
	s := tr.Scale
	if s <= 0 {
		s = 1
	}
	// Bottom-left of scaled source page in PDF bottom-up canvas space:
	pdfY := canvasH - (tr.OffsetY + tr.PageHeight*s)
	fmt.Fprintf(w, "q %.6f 0 0 %.6f %.3f %.3f cm /%s Do Q\n", s, s, tr.OffsetX, pdfY, name)
}

func drawPlaceholderPage(w *bytes.Buffer, x, y, width, height float64, label string, accent palette.Color) {
	// Light neutral background + clip + subtle diagonal hatch lines + centered label.
	fmt.Fprintf(w, "q 0.97 0.98 0.99 rg %.3f %.3f %.3f %.3f re f ", x, y, width, height)
	fmt.Fprintf(w, "%.3f %.3f %.3f %.3f re W n ", x, y, width, height)
	fmt.Fprintf(w, "0.6 w 0.86 0.89 0.91 RG ")
	const step = 18.0
	for d := -height; d <= width+height; d += step {
		fmt.Fprintf(w, "%.3f %.3f m %.3f %.3f l S ", x+d, y, x+d+height, y+height)
	}
	fmt.Fprintf(w, "Q\n")

	// Subtle border around placeholder.
	fmt.Fprintf(w, "q 0.75 w 0.82 0.84 0.87 RG %.3f %.3f %.3f %.3f re S Q\n", x+0.5, y+0.5, width-1, height-1)

	// Centered pill badge + label.
	badgeW := 160.0
	badgeH := 34.0
	bx := x + (width-badgeW)/2.0
	by := y + (height-badgeH)/2.0
	fmt.Fprintf(w, "q 1 1 1 rg %.3f %.3f %.3f %.3f re f ", bx, by, badgeW, badgeH)
	fmt.Fprintf(w, "1.2 w %.4f %.4f %.4f RG %.3f %.3f %.3f %.3f re S ",
		accent.R, accent.G, accent.B, bx, by, badgeW, badgeH)
	textW := float64(len(label)) * 7.8
	tx := bx + (badgeW-textW)/2.0
	ty := by + 12.0
	fmt.Fprintf(w, "BT /F2 13 Tf %.4f %.4f %.4f rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		accent.R, accent.G, accent.B, tx, ty, escapePDFText(label))
}
