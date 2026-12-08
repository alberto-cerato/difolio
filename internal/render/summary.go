package render

import (
	"bytes"
	"fmt"
	"math"
	"time"

	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/palette"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// buildSummaryCoverPage creates Page 1 (Summary Cover Page) with metadata, Diff Scorecard,
// and an Interactive Change Index containing clickable internal PDF link annotations jumping
// directly to each changed comparison spread.
func buildSummaryCoverPage(
	dst *pdfmodel.XRefTable,
	pagesRef *types.IndirectRef,
	fontRegRef *types.IndirectRef,
	fontBoldRef *types.IndirectRef,
	extGStates map[string]*types.IndirectRef,
	result diff.DiffResult,
	spreadRefs []*types.IndirectRef,
	coverW, coverH float64,
	pal palette.Palette,
	showConnectors bool,
) (*types.IndirectRef, error) {
	if coverW <= 0 || coverH <= 0 {
		coverW, coverH = 792, 612
	}

	var stream bytes.Buffer
	margin := 48.0
	contentW := coverW - 2*margin

	// Clean white background + subtle top accent stripe.
	fmt.Fprintf(&stream, "q 1 1 1 rg 0 0 %.3f %.3f re f Q\n", coverW, coverH)
	fmt.Fprintf(&stream, "q 0.12 0.16 0.22 rg 0 %.3f %.3f 6 re f Q\n", coverH-6, coverW)

	// Header title & subtitle.
	cursorY := coverH - 54.0
	fmt.Fprintf(&stream, "q BT /F2 24 Tf 0.10 0.14 0.20 rg 1 0 0 1 %.3f %.3f Tm (difolio) Tj ET Q\n", margin, cursorY)
	fmt.Fprintf(&stream, "q BT /F1 11 Tf 0.40 0.45 0.52 rg 1 0 0 1 %.3f %.3f Tm (Semantic Side-by-Side PDF Comparison Report) Tj ET Q\n", margin+96, cursorY+4)

	ts := result.GeneratedAt.UTC().Format(time.RFC3339)
	fmt.Fprintf(&stream, "q BT /F1 9.5 Tf 0.45 0.50 0.56 rg 1 0 0 1 %.3f %.3f Tm (Generated: %s  |  Palette: %s) Tj ET Q\n",
		margin, cursorY-18, escapePDFText(ts), escapePDFText(pal.Name))

	// Metadata box.
	cursorY -= 34.0
	metaH := 62.0
	metaBot := cursorY - metaH
	fmt.Fprintf(&stream, "q 0.96 0.97 0.98 rg %.3f %.3f %.3f %.3f re f 0.6 w 0.84 0.87 0.90 RG %.3f %.3f %.3f %.3f re S Q\n",
		margin, metaBot, contentW, metaH, margin, metaBot, contentW, metaH)

	oldLine := fmt.Sprintf("OLD (Left):   %s   (%s, %d pages)",
		result.OldMeta.FileName, formatFileSize(result.OldMeta.FileSize), result.OldMeta.PageCount)
	newLine := fmt.Sprintf("NEW (Right):  %s   (%s, %d pages)",
		result.NewMeta.FileName, formatFileSize(result.NewMeta.FileSize), result.NewMeta.PageCount)

	fmt.Fprintf(&stream, "q BT /F1 10.5 Tf 0.15 0.19 0.24 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		margin+14, cursorY-24, escapePDFText(oldLine))
	fmt.Fprintf(&stream, "q BT /F1 10.5 Tf 0.15 0.19 0.24 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		margin+14, cursorY-44, escapePDFText(newLine))

	// Diff Scorecard (4 metric cards).
	cursorY = metaBot - 26.0
	fmt.Fprintf(&stream, "q BT /F2 12 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (Diff Scorecard) Tj ET Q\n", margin, cursorY)

	cursorY -= 12.0
	cardGap := 12.0
	cardW := (contentW - 3*cardGap) / 4.0
	cardH := 56.0
	cardBot := cursorY - cardH

	cards := []struct {
		label string
		count int
		col   palette.Color
	}{
		{"Additions", result.Scorecard.Additions, pal.AdditionStroke},
		{"Deletions", result.Scorecard.Deletions, pal.DeletionStroke},
		{"Modifications", result.Scorecard.Modifications, pal.ModificationStroke},
		{"Visual Asset Changes", result.Scorecard.VisualAssetChanges, pal.AssetStroke},
	}

	for i, c := range cards {
		cx := margin + float64(i)*(cardW+cardGap)
		fmt.Fprintf(&stream, "q 0.98 0.99 1.00 rg %.3f %.3f %.3f %.3f re f 0.6 w 0.85 0.88 0.91 RG %.3f %.3f %.3f %.3f re S ",
			cx, cardBot, cardW, cardH, cx, cardBot, cardW, cardH)
		fmt.Fprintf(wOr(&stream), "%.4f %.4f %.4f rg %.3f %.3f 4 %.3f re f ",
			c.col.R, c.col.G, c.col.B, cx, cardBot, cardH)
		fmt.Fprintf(&stream, "BT /F2 20 Tf %.4f %.4f %.4f rg 1 0 0 1 %.3f %.3f Tm (%d) Tj ET ",
			c.col.R, c.col.G, c.col.B, cx+14, cardBot+24, c.count)
		fmt.Fprintf(&stream, "BT /F1 9 Tf 0.35 0.40 0.46 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
			cx+14, cardBot+9, escapePDFText(c.label))
	}

	// Compact Visual Legend strip explaining highlights, margin bars, asset boxes, and gutter connectors.
	cursorY = cardBot - 22.0
	fmt.Fprintf(&stream, "q BT /F2 11 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (Visual Legend) Tj ET Q\n", margin, cursorY)
	cursorY -= 8.0
	legendH := 44.0
	legendBot := cursorY - legendH
	fmt.Fprintf(&stream, "q 0.98 0.985 0.99 rg %.3f %.3f %.3f %.3f re f 0.6 w 0.85 0.88 0.91 RG %.3f %.3f %.3f %.3f re S Q\n",
		margin, legendBot, contentW, legendH, margin, legendBot, contentW, legendH)
	drawSummaryLegend(&stream, margin+10.0, legendBot, contentW-20.0, legendH, pal, showConnectors)

	// Interactive Change Index section.
	cursorY = legendBot - 24.0
	fmt.Fprintf(&stream, "q BT /F2 12 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (Interactive Change Index) Tj ET Q\n", margin, cursorY)

	var annotRefs types.Array

	// Collect spreads that contain changes.
	type changedRow struct {
		spread diff.SpreadDiff
		ref    *types.IndirectRef
	}
	var changed []changedRow
	for i, sp := range result.Spreads {
		if sp.Summary.HasChanges() && i < len(spreadRefs) {
			changed = append(changed, changedRow{spread: sp, ref: spreadRefs[i]})
		}
	}

	if len(changed) == 0 {
		cursorY -= 26.0
		fmt.Fprintf(&stream, "q BT /F1 11 Tf 0.20 0.45 0.28 rg 1 0 0 1 %.3f %.3f Tm (0 changes found - documents are semantically identical.) Tj ET Q\n",
			margin, cursorY)
	} else {
		// Table header.
		cursorY -= 18.0
		rowH := 20.0
		fmt.Fprintf(&stream, "q 0.93 0.95 0.97 rg %.3f %.3f %.3f %.3f re f ", margin, cursorY-rowH+5, contentW, rowH)
		fmt.Fprintf(&stream, "BT /F2 9.5 Tf 0.20 0.25 0.31 rg 1 0 0 1 %.3f %.3f Tm (Spread / Pages) Tj ET ", margin+8, cursorY-9)
		fmt.Fprintf(&stream, "BT /F2 9.5 Tf 0.20 0.25 0.31 rg 1 0 0 1 %.3f %.3f Tm (Status / Summary) Tj ET ", margin+200, cursorY-9)
		fmt.Fprintf(&stream, "BT /F2 9.5 Tf 0.20 0.25 0.31 rg 1 0 0 1 %.3f %.3f Tm (Action) Tj ET Q\n", margin+contentW-90, cursorY-9)

		cursorY -= rowH
		maxRows := int(math.Floor((cursorY - margin) / rowH))
		if maxRows < 1 {
			maxRows = 1
		}
		if len(changed) > maxRows && maxRows > 1 {
			maxRows--
		}

		for idx, item := range changed {
			if idx >= maxRows {
				rem := len(changed) - maxRows
				fmt.Fprintf(&stream, "q BT /F1 9 Tf 0.45 0.50 0.56 rg 1 0 0 1 %.3f %.3f Tm (... and %d more changed spreads) Tj ET Q\n",
					margin+8, cursorY-9, rem)
				break
			}

			rowBot := cursorY - rowH + 5
			if idx%2 == 1 {
				fmt.Fprintf(&stream, "q 0.98 0.985 0.99 rg %.3f %.3f %.3f %.3f re f Q\n", margin, rowBot, contentW, rowH)
			}
			fmt.Fprintf(&stream, "q 0.4 w 0.88 0.90 0.92 RG %.3f %.3f m %.3f %.3f l S Q\n",
				margin, rowBot, margin+contentW, rowBot)

			spreadLabel := formatSpreadLabel(item.spread.Summary)
			summaryDesc := formatSummaryLine(item.spread.Summary)

			fmt.Fprintf(&stream, "q BT /F2 9.5 Tf 0.04 0.35 0.65 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET ",
				margin+8, cursorY-9, escapePDFText(spreadLabel))
			fmt.Fprintf(&stream, "BT /F1 9.5 Tf 0.20 0.24 0.29 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET ",
				margin+200, cursorY-9, escapePDFText(summaryDesc))
			fmt.Fprintf(&stream, "BT /F2 9 Tf 0.04 0.35 0.65 rg 1 0 0 1 %.3f %.3f Tm (Jump to spread ->) Tj ET Q\n",
				margin+contentW-90, cursorY-9)

			// Clickable internal PDF Link annotation jumping directly to the spread page object.
			linkDict := types.Dict{
				"Type":    types.Name("Annot"),
				"Subtype": types.Name("Link"),
				"Rect":    types.Array{types.Float(margin), types.Float(rowBot), types.Float(margin + contentW), types.Float(rowBot + rowH)},
				"Border":  types.Array{types.Integer(0), types.Integer(0), types.Integer(0)},
				"Dest":    types.Array{*item.ref, types.Name("Fit")},
			}
			linkRef, err := dst.IndRefForNewObject(linkDict)
			if err != nil {
				return nil, fmt.Errorf("register summary link annotation: %w", err)
			}
			annotRefs = append(annotRefs, *linkRef)

			cursorY -= rowH
		}
	}

	contentSD, err := dst.NewStreamDictForBuf(stream.Bytes())
	if err != nil {
		return nil, fmt.Errorf("create summary content stream: %w", err)
	}
	if err := contentSD.Encode(); err != nil {
		return nil, fmt.Errorf("encode summary content stream: %w", err)
	}
	contentRef, err := dst.IndRefForNewObject(*contentSD)
	if err != nil {
		return nil, fmt.Errorf("register summary content stream: %w", err)
	}

	gsDict := types.Dict{}
	for name, ref := range extGStates {
		gsDict[name] = *ref
	}

	pageDict := types.Dict{
		"Type":     types.Name("Page"),
		"Parent":   *pagesRef,
		"MediaBox": types.Array{types.Float(0), types.Float(0), types.Float(coverW), types.Float(coverH)},
		"Resources": types.Dict{
			"Font": types.Dict{
				"F1": *fontRegRef,
				"F2": *fontBoldRef,
			},
			"ExtGState": gsDict,
		},
		"Contents": *contentRef,
	}
	if len(annotRefs) > 0 {
		pageDict["Annots"] = annotRefs
	}

	pageRef, err := dst.IndRefForNewObject(pageDict)
	if err != nil {
		return nil, fmt.Errorf("register summary cover page: %w", err)
	}
	return pageRef, nil
}

func drawSummaryLegend(w *bytes.Buffer, x, y, width, height float64, pal palette.Palette, showConnectors bool) {
	cols := 4.0
	if showConnectors {
		cols = 5.0
	}
	colW := width / cols
	swW := 26.0
	swH := 13.0
	swY := y + height - 20.0
	titleY := swY + 3.0
	subY := y + 8.0

	// 1. Addition
	c0 := x
	fmt.Fprintf(w, "q /GSAddFill gs %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f Q\n",
		pal.AdditionFill.R, pal.AdditionFill.G, pal.AdditionFill.B, c0, swY, swW, swH)
	if pal.AdditionUnderline {
		fmt.Fprintf(w, "q 1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
			pal.AdditionStroke.R, pal.AdditionStroke.G, pal.AdditionStroke.B, c0, swY, c0+swW, swY)
	}
	fmt.Fprintf(w, "q %.4f %.4f %.4f rg %.3f %.3f 3 %.3f re f Q\n",
		pal.AdditionStroke.R, pal.AdditionStroke.G, pal.AdditionStroke.B, c0+swW+2.5, swY, swH)
	fmt.Fprintf(w, "q BT /F2 9 Tf 0.14 0.18 0.24 rg 1 0 0 1 %.3f %.3f Tm (Addition) Tj ET ", c0+swW+10, titleY)
	fmt.Fprintf(w, "BT /F1 7.8 Tf 0.40 0.45 0.52 rg 1 0 0 1 %.3f %.3f Tm (New text + right margin bar) Tj ET Q\n", c0, subY)

	// 2. Deletion
	c1 := x + colW
	fmt.Fprintf(w, "q %.4f %.4f %.4f rg %.3f %.3f 3 %.3f re f Q\n",
		pal.DeletionStroke.R, pal.DeletionStroke.G, pal.DeletionStroke.B, c1, swY, swH)
	fmt.Fprintf(w, "q /GSDelFill gs %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f Q\n",
		pal.DeletionFill.R, pal.DeletionFill.G, pal.DeletionFill.B, c1+5.5, swY, swW, swH)
	fmt.Fprintf(w, "q 1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
		pal.DeletionStroke.R, pal.DeletionStroke.G, pal.DeletionStroke.B, c1+5.5, swY+swH/2.0, c1+5.5+swW, swY+swH/2.0)
	fmt.Fprintf(w, "q BT /F2 9 Tf 0.14 0.18 0.24 rg 1 0 0 1 %.3f %.3f Tm (Deletion) Tj ET ", c1+swW+12, titleY)
	fmt.Fprintf(w, "BT /F1 7.8 Tf 0.40 0.45 0.52 rg 1 0 0 1 %.3f %.3f Tm (Removed text + left margin bar) Tj ET Q\n", c1, subY)

	// 3. Modification (word-level red/green diff, no yellow macro highlight)
	c2 := x + 2*colW
	halfW := (swW - 2.0) / 2.0
	fmt.Fprintf(w, "q /GSDelFill gs %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f Q\n",
		pal.DeletionFill.R, pal.DeletionFill.G, pal.DeletionFill.B, c2, swY, halfW, swH)
	fmt.Fprintf(w, "q 1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
		pal.DeletionStroke.R, pal.DeletionStroke.G, pal.DeletionStroke.B, c2, swY+swH/2.0, c2+halfW, swY+swH/2.0)
	fmt.Fprintf(w, "q /GSAddFill gs %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f Q\n",
		pal.AdditionFill.R, pal.AdditionFill.G, pal.AdditionFill.B, c2+halfW+2.0, swY, halfW, swH)
	fmt.Fprintf(w, "q 1 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f l S Q\n",
		pal.AdditionStroke.R, pal.AdditionStroke.G, pal.AdditionStroke.B, c2+halfW+2.0, swY, c2+swW, swY)
	fmt.Fprintf(w, "q BT /F2 9 Tf 0.14 0.18 0.24 rg 1 0 0 1 %.3f %.3f Tm (Modification) Tj ET ", c2+swW+8, titleY)
	fmt.Fprintf(w, "BT /F1 7.8 Tf 0.40 0.45 0.52 rg 1 0 0 1 %.3f %.3f Tm (Word-level red / green diff) Tj ET Q\n", c2, subY)

	// 4. Visual Asset Change
	c3 := x + 3*colW
	dash := formatDash(pal.AssetDashPattern)
	fmt.Fprintf(w, "q 1.5 w %s %.4f %.4f %.4f RG %.3f %.3f %.3f %.3f re S Q\n",
		dash, pal.AssetStroke.R, pal.AssetStroke.G, pal.AssetStroke.B, c3+1, swY+1, swW-2, swH-2)
	fmt.Fprintf(w, "q BT /F2 9 Tf 0.14 0.18 0.24 rg 1 0 0 1 %.3f %.3f Tm (Visual Asset) Tj ET ", c3+swW+8, titleY)
	fmt.Fprintf(w, "BT /F1 7.8 Tf 0.40 0.45 0.52 rg 1 0 0 1 %.3f %.3f Tm (Image / vector diff + badge) Tj ET Q\n", c3, subY)

	// 5. Optional Gutter Connector (only shown when --show-connectors is enabled)
	if showConnectors {
		c4 := x + 4*colW
		fmt.Fprintf(w, "q /GSConn gs 1.2 w %.4f %.4f %.4f RG %.3f %.3f m %.3f %.3f %.3f %.3f %.3f %.3f c S Q\n",
			pal.ConnectorStroke.R, pal.ConnectorStroke.G, pal.ConnectorStroke.B,
			c4, swY+swH-2, c4+swW*0.4, swY+swH-2, c4+swW*0.6, swY+2, c4+swW, swY+2)
		fmt.Fprintf(w, "q BT /F2 9 Tf 0.14 0.18 0.24 rg 1 0 0 1 %.3f %.3f Tm (Connector) Tj ET ", c4+swW+8, titleY)
		fmt.Fprintf(w, "BT /F1 7.8 Tf 0.40 0.45 0.52 rg 1 0 0 1 %.3f %.3f Tm (Links blocks across gutter) Tj ET Q\n", c4, subY)
	}
}

func wOr(b *bytes.Buffer) *bytes.Buffer {
	return b
}

func formatSpreadLabel(s diff.PageChangeSummary) string {
	switch s.Kind {
	case diff.SpreadPageAdded:
		return fmt.Sprintf("Spread %d  (New p.%d ADDED)", s.SpreadIndex, s.NewPageNumber)
	case diff.SpreadPageDeleted:
		return fmt.Sprintf("Spread %d  (Old p.%d DELETED)", s.SpreadIndex, s.OldPageNumber)
	default:
		return fmt.Sprintf("Spread %d  (Old p.%d -> New p.%d)", s.SpreadIndex, s.OldPageNumber, s.NewPageNumber)
	}
}

func formatSummaryLine(s diff.PageChangeSummary) string {
	return fmt.Sprintf("+%d add, -%d del, ~%d mod, %d asset",
		s.Additions, s.Deletions, s.Modifications, s.VisualAssetChanges)
}

func formatFileSize(n int64) string {
	switch {
	case n >= 1024*1024:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
	case n >= 1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
