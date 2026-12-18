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

type changedSpreadRow struct {
	spread diff.SpreadDiff
	ref    *types.IndirectRef
}

// buildSummaryCoverPages creates the Summary Cover Page (Page 1) with metadata, Diff Scorecard,
// Visual Legend, and an Interactive Change Index containing clickable internal PDF link annotations
// jumping directly to each changed comparison spread. When the number of changed spreads exceeds
// Page 1 capacity, additional continuation index pages are appended so every changed spread gets
// a clickable link without truncation.
func buildSummaryCoverPages(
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
	issuesURL string,
) ([]*types.IndirectRef, error) {
	if coverW <= 0 || coverH <= 0 {
		coverW, coverH = 792, 612
	}

	const (
		margin  = 48.0
		rowH    = 20.0
		footerH = 24.0
	)
	contentW := coverW - 2*margin

	// Collect spreads that contain changes.
	var changed []changedSpreadRow
	for i, sp := range result.Spreads {
		if sp.Summary.HasChanges() && i < len(spreadRefs) {
			changed = append(changed, changedSpreadRow{spread: sp, ref: spreadRefs[i]})
		}
	}

	var p1Stream bytes.Buffer

	// Clean white background + subtle top accent stripe.
	fmt.Fprintf(&p1Stream, "q 1 1 1 rg 0 0 %.3f %.3f re f Q\n", coverW, coverH)
	fmt.Fprintf(&p1Stream, "q 0.12 0.16 0.22 rg 0 %.3f %.3f 6 re f Q\n", coverH-6, coverW)

	// Header title & subtitle.
	cursorY := coverH - 54.0
	fmt.Fprintf(&p1Stream, "q BT /F2 24 Tf 0.10 0.14 0.20 rg 1 0 0 1 %.3f %.3f Tm (difolio) Tj ET Q\n", margin, cursorY)
	fmt.Fprintf(&p1Stream, "q BT /F1 11 Tf 0.40 0.45 0.52 rg 1 0 0 1 %.3f %.3f Tm (Semantic Side-by-Side PDF Comparison Report) Tj ET Q\n", margin+96, cursorY+4)

	ts := result.GeneratedAt.UTC().Format(time.RFC3339)
	fmt.Fprintf(&p1Stream, "q BT /F1 9.5 Tf 0.45 0.50 0.56 rg 1 0 0 1 %.3f %.3f Tm (Generated: %s  |  Palette: %s) Tj ET Q\n",
		margin, cursorY-18, escapePDFText(ts), escapePDFText(pal.Name))

	// Top-right clickable link to the project issue tracker for easy bug reporting.
	var p1HeaderAnnots types.Array
	if issuesURL != "" {
		linkRef, err := writeSummaryIssuesLink(dst, &p1Stream, margin+contentW, cursorY, issuesURL)
		if err != nil {
			return nil, err
		}
		p1HeaderAnnots = append(p1HeaderAnnots, *linkRef)
	}

	// Metadata box.
	cursorY -= 34.0
	metaH := 62.0
	metaBot := cursorY - metaH
	fmt.Fprintf(&p1Stream, "q 0.96 0.97 0.98 rg %.3f %.3f %.3f %.3f re f 0.6 w 0.84 0.87 0.90 RG %.3f %.3f %.3f %.3f re S Q\n",
		margin, metaBot, contentW, metaH, margin, metaBot, contentW, metaH)

	oldLine := fmt.Sprintf("OLD (Left):   %s   (%s, %d pages)",
		result.OldMeta.FileName, formatFileSize(result.OldMeta.FileSize), result.OldMeta.PageCount)
	newLine := fmt.Sprintf("NEW (Right):  %s   (%s, %d pages)",
		result.NewMeta.FileName, formatFileSize(result.NewMeta.FileSize), result.NewMeta.PageCount)

	fmt.Fprintf(&p1Stream, "q BT /F1 10.5 Tf 0.15 0.19 0.24 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		margin+14, cursorY-24, escapePDFText(oldLine))
	fmt.Fprintf(&p1Stream, "q BT /F1 10.5 Tf 0.15 0.19 0.24 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		margin+14, cursorY-44, escapePDFText(newLine))

	// Diff Scorecard (4 metric cards).
	cursorY = metaBot - 26.0
	fmt.Fprintf(&p1Stream, "q BT /F2 12 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (Diff Scorecard) Tj ET Q\n", margin, cursorY)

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
		fmt.Fprintf(&p1Stream, "q 0.98 0.99 1.00 rg %.3f %.3f %.3f %.3f re f 0.6 w 0.85 0.88 0.91 RG %.3f %.3f %.3f %.3f re S ",
			cx, cardBot, cardW, cardH, cx, cardBot, cardW, cardH)
		fmt.Fprintf(&p1Stream, "%.4f %.4f %.4f rg %.3f %.3f 4 %.3f re f ",
			c.col.R, c.col.G, c.col.B, cx, cardBot, cardH)
		fmt.Fprintf(&p1Stream, "BT /F2 20 Tf %.4f %.4f %.4f rg 1 0 0 1 %.3f %.3f Tm (%d) Tj ET ",
			c.col.R, c.col.G, c.col.B, cx+14, cardBot+24, c.count)
		fmt.Fprintf(&p1Stream, "BT /F1 9 Tf 0.35 0.40 0.46 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
			cx+14, cardBot+9, escapePDFText(c.label))
	}

	// Compact Visual Legend strip explaining highlights, margin bars, asset boxes, and gutter connectors.
	cursorY = cardBot - 22.0
	fmt.Fprintf(&p1Stream, "q BT /F2 11 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (Visual Legend) Tj ET Q\n", margin, cursorY)
	cursorY -= 8.0
	legendH := 44.0
	legendBot := cursorY - legendH
	fmt.Fprintf(&p1Stream, "q 0.98 0.985 0.99 rg %.3f %.3f %.3f %.3f re f 0.6 w 0.85 0.88 0.91 RG %.3f %.3f %.3f %.3f re S Q\n",
		margin, legendBot, contentW, legendH, margin, legendBot, contentW, legendH)
	drawSummaryLegend(&p1Stream, margin+10.0, legendBot, contentW-20.0, legendH, pal, showConnectors)

	// Interactive Change Index section.
	cursorY = legendBot - 24.0
	if len(changed) == 0 {
		fmt.Fprintf(&p1Stream, "q BT /F2 12 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (Interactive Change Index) Tj ET Q\n", margin, cursorY)
		cursorY -= 26.0
		fmt.Fprintf(&p1Stream, "q BT /F1 11 Tf 0.20 0.45 0.28 rg 1 0 0 1 %.3f %.3f Tm (0 changes found - documents are semantically identical.) Tj ET Q\n",
			margin, cursorY)
		p1Ref, err := registerSummaryPage(dst, pagesRef, fontRegRef, fontBoldRef, extGStates, p1Stream.Bytes(), p1HeaderAnnots, coverW, coverH)
		if err != nil {
			return nil, err
		}
		return []*types.IndirectRef{p1Ref}, nil
	}

	tableHeaderY := cursorY - 18.0
	firstRowY := tableHeaderY - rowH
	singlePageCapacity := maxInt(1, int(math.Floor((firstRowY-margin)/rowH)))

	// Single-page fast path: all changed spreads fit cleanly on Page 1.
	if len(changed) <= singlePageCapacity {
		fmt.Fprintf(&p1Stream, "q BT /F2 12 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (Interactive Change Index) Tj ET Q\n", margin, cursorY)
		writeSummaryTableHeader(&p1Stream, margin, contentW, tableHeaderY, rowH)
		rowAnnots, err := writeSummaryTableRows(dst, &p1Stream, changed, margin, contentW, firstRowY, rowH)
		if err != nil {
			return nil, err
		}
		allP1Annots := append(p1HeaderAnnots, rowAnnots...)
		p1Ref, err := registerSummaryPage(dst, pagesRef, fontRegRef, fontBoldRef, extGStates, p1Stream.Bytes(), allP1Annots, coverW, coverH)
		if err != nil {
			return nil, err
		}
		return []*types.IndirectRef{p1Ref}, nil
	}

	// Paginated path: split changed spreads across Page 1 + continuation index pages.
	page1Capacity := maxInt(1, int(math.Floor((firstRowY-(margin+footerH))/rowH)))
	contTableHeaderY := coverH - 80.0
	contFirstRowY := contTableHeaderY - rowH
	contPageCapacity := maxInt(1, int(math.Floor((contFirstRowY-(margin+footerH))/rowH)))

	chunks := paginateChangedRows(changed, page1Capacity, contPageCapacity)
	totalPages := len(chunks)

	// Render Summary Page 1.
	p1Heading := fmt.Sprintf("Interactive Change Index  (%d changed spreads - Page 1 of %d)", len(changed), totalPages)
	fmt.Fprintf(&p1Stream, "q BT /F2 12 Tf 0.12 0.16 0.22 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		margin, cursorY, escapePDFText(p1Heading))
	writeSummaryTableHeader(&p1Stream, margin, contentW, tableHeaderY, rowH)
	p1RowAnnots, err := writeSummaryTableRows(dst, &p1Stream, chunks[0], margin, contentW, firstRowY, rowH)
	if err != nil {
		return nil, err
	}
	writeSummaryFooter(&p1Stream, margin, contentW, margin+4.0, 1, len(chunks[0]), len(changed), 1, totalPages)

	allP1Annots := append(p1HeaderAnnots, p1RowAnnots...)
	p1Ref, err := registerSummaryPage(dst, pagesRef, fontRegRef, fontBoldRef, extGStates, p1Stream.Bytes(), allP1Annots, coverW, coverH)
	if err != nil {
		return nil, err
	}

	summaryRefs := make([]*types.IndirectRef, 0, totalPages)
	summaryRefs = append(summaryRefs, p1Ref)

	// Render Continuation Summary Pages (Page 2..totalPages).
	rowOffset := len(chunks[0])
	for pageIdx := 1; pageIdx < totalPages; pageIdx++ {
		chunk := chunks[pageIdx]
		pageNum := pageIdx + 1

		var contStream bytes.Buffer
		fmt.Fprintf(&contStream, "q 1 1 1 rg 0 0 %.3f %.3f re f Q\n", coverW, coverH)
		fmt.Fprintf(&contStream, "q 0.12 0.16 0.22 rg 0 %.3f %.3f 6 re f Q\n", coverH-6, coverW)

		// Compact continuation header.
		hdrY := coverH - 46.0
		fmt.Fprintf(&contStream, "q BT /F2 16 Tf 0.10 0.14 0.20 rg 1 0 0 1 %.3f %.3f Tm (difolio) Tj ET Q\n", margin, hdrY)
		contTitle := fmt.Sprintf("Interactive Change Index (continued - Page %d of %d)", pageNum, totalPages)
		fmt.Fprintf(&contStream, "q BT /F2 11 Tf 0.25 0.30 0.36 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
			margin+72, hdrY+2, escapePDFText(contTitle))
		fmt.Fprintf(&contStream, "q 0.6 w 0.84 0.87 0.90 RG %.3f %.3f m %.3f %.3f l S Q\n",
			margin, coverH-62.0, margin+contentW, coverH-62.0)

		writeSummaryTableHeader(&contStream, margin, contentW, contTableHeaderY, rowH)
		annots, err := writeSummaryTableRows(dst, &contStream, chunk, margin, contentW, contFirstRowY, rowH)
		if err != nil {
			return nil, err
		}
		writeSummaryFooter(&contStream, margin, contentW, margin+4.0, rowOffset+1, rowOffset+len(chunk), len(changed), pageNum, totalPages)
		rowOffset += len(chunk)

		ref, err := registerSummaryPage(dst, pagesRef, fontRegRef, fontBoldRef, extGStates, contStream.Bytes(), annots, coverW, coverH)
		if err != nil {
			return nil, err
		}
		summaryRefs = append(summaryRefs, ref)
	}

	return summaryRefs, nil
}

func writeSummaryIssuesLink(dst *pdfmodel.XRefTable, stream *bytes.Buffer, rightX, titleY float64, issuesURL string) (*types.IndirectRef, error) {
	// Exact Adobe Standard-14 Helvetica AFM widths at 9.5pt so the inline text link
	// aligns flush with the right edge of the metadata box on the subtitle baseline.
	const (
		fontSize = 9.5
		prefixW  = 61.266 // "Found a bug? "
		linkW    = 65.978 // "Report an issue"
	)
	y := titleY - 18.0
	linkX := rightX - linkW
	prefixX := linkX - prefixW

	fmt.Fprintf(stream, "q BT /F1 %.1f Tf 0.45 0.50 0.56 rg 1 0 0 1 %.3f %.3f Tm (Found a bug? ) Tj ET ",
		fontSize, prefixX, y)
	fmt.Fprintf(stream, "BT /F1 %.1f Tf 0.04 0.35 0.65 rg 1 0 0 1 %.3f %.3f Tm (Report an issue) Tj ET ",
		fontSize, linkX, y)
	fmt.Fprintf(stream, "0.5 w 0.04 0.35 0.65 RG %.3f %.3f m %.3f %.3f l S Q\n",
		linkX, y-1.8, rightX, y-1.8)

	linkDict := types.Dict{
		"Type":    types.Name("Annot"),
		"Subtype": types.Name("Link"),
		"Rect":    types.Array{types.Float(prefixX), types.Float(y - 3.5), types.Float(rightX), types.Float(y + 10.0)},
		"Border":  types.Array{types.Integer(0), types.Integer(0), types.Integer(0)},
		"A": types.Dict{
			"Type": types.Name("Action"),
			"S":    types.Name("URI"),
			"URI":  types.StringLiteral(escapePDFText(issuesURL)),
		},
	}
	linkRef, err := dst.IndRefForNewObject(linkDict)
	if err != nil {
		return nil, fmt.Errorf("register summary issues uri annotation: %w", err)
	}
	return linkRef, nil
}

func paginateChangedRows(rows []changedSpreadRow, firstCap, contCap int) [][]changedSpreadRow {
	if firstCap < 1 {
		firstCap = 1
	}
	if contCap < 1 {
		contCap = 1
	}
	if len(rows) <= firstCap {
		return [][]changedSpreadRow{rows}
	}
	chunks := [][]changedSpreadRow{rows[:firstCap]}
	for i := firstCap; i < len(rows); i += contCap {
		end := i + contCap
		if end > len(rows) {
			end = len(rows)
		}
		chunks = append(chunks, rows[i:end])
	}
	return chunks
}

func writeSummaryTableHeader(stream *bytes.Buffer, margin, contentW, topY, rowH float64) {
	fmt.Fprintf(stream, "q 0.93 0.95 0.97 rg %.3f %.3f %.3f %.3f re f ", margin, topY-rowH+5, contentW, rowH)
	fmt.Fprintf(stream, "BT /F2 9.5 Tf 0.20 0.25 0.31 rg 1 0 0 1 %.3f %.3f Tm (Spread / Pages) Tj ET ", margin+8, topY-9)
	fmt.Fprintf(stream, "BT /F2 9.5 Tf 0.20 0.25 0.31 rg 1 0 0 1 %.3f %.3f Tm (Status / Summary) Tj ET ", margin+200, topY-9)
	fmt.Fprintf(stream, "BT /F2 9.5 Tf 0.20 0.25 0.31 rg 1 0 0 1 %.3f %.3f Tm (Action) Tj ET Q\n", margin+contentW-90, topY-9)
}

func writeSummaryTableRows(
	dst *pdfmodel.XRefTable,
	stream *bytes.Buffer,
	rows []changedSpreadRow,
	margin, contentW, startY, rowH float64,
) (types.Array, error) {
	annotRefs := make(types.Array, 0, len(rows))
	cursorY := startY
	for idx, item := range rows {
		rowBot := cursorY - rowH + 5
		if idx%2 == 1 {
			fmt.Fprintf(stream, "q 0.98 0.985 0.99 rg %.3f %.3f %.3f %.3f re f Q\n", margin, rowBot, contentW, rowH)
		}
		fmt.Fprintf(stream, "q 0.4 w 0.88 0.90 0.92 RG %.3f %.3f m %.3f %.3f l S Q\n",
			margin, rowBot, margin+contentW, rowBot)

		spreadLabel := formatSpreadLabel(item.spread.Summary)
		summaryDesc := formatSummaryLine(item.spread.Summary)

		fmt.Fprintf(stream, "q BT /F2 9.5 Tf 0.04 0.35 0.65 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET ",
			margin+8, cursorY-9, escapePDFText(spreadLabel))
		fmt.Fprintf(stream, "BT /F1 9.5 Tf 0.20 0.24 0.29 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET ",
			margin+200, cursorY-9, escapePDFText(summaryDesc))
		fmt.Fprintf(stream, "BT /F2 9 Tf 0.04 0.35 0.65 rg 1 0 0 1 %.3f %.3f Tm (Jump to spread ->) Tj ET Q\n",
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
	return annotRefs, nil
}

func writeSummaryFooter(stream *bytes.Buffer, margin, contentW, footerY float64, startIdx, endIdx, totalChanged, pageNum, totalPages int) {
	fmt.Fprintf(stream, "q 0.5 w 0.84 0.87 0.90 RG %.3f %.3f m %.3f %.3f l S Q\n",
		margin, footerY+12.0, margin+contentW, footerY+12.0)

	leftText := fmt.Sprintf("Showing %d-%d of %d changed spreads", startIdx, endIdx, totalChanged)
	fmt.Fprintf(stream, "q BT /F1 8.5 Tf 0.42 0.47 0.53 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		margin, footerY, escapePDFText(leftText))

	rightText := fmt.Sprintf("Summary Page %d of %d", pageNum, totalPages)
	if pageNum < totalPages {
		rightText += "  |  Continued on next page ->"
	}
	// Right-align conservatively using Helvetica 8.5pt average width (~4.4pt/char).
	rightX := margin + contentW - float64(len(rightText))*4.4
	if rightX < margin+220 {
		rightX = margin + 220
	}
	fmt.Fprintf(stream, "q BT /F1 8.5 Tf 0.42 0.47 0.53 rg 1 0 0 1 %.3f %.3f Tm (%s) Tj ET Q\n",
		rightX, footerY, escapePDFText(rightText))
}

func registerSummaryPage(
	dst *pdfmodel.XRefTable,
	pagesRef, fontRegRef, fontBoldRef *types.IndirectRef,
	extGStates map[string]*types.IndirectRef,
	streamBytes []byte,
	annotRefs types.Array,
	coverW, coverH float64,
) (*types.IndirectRef, error) {
	contentSD, err := dst.NewStreamDictForBuf(streamBytes)
	if err != nil {
		return nil, fmt.Errorf("create summary content stream: %w", err)
	}
	if err := contentSD.Encode(); err != nil {
		return nil, fmt.Errorf("encode summary content stream: %w", err)
	}
	if len(contentSD.Raw) > 0 {
		contentSD.Content = nil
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

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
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

func formatSpreadLabel(s diff.PageChangeSummary) string {
	switch s.Kind {
	case diff.SpreadOverflow:
		if s.OldPageNumber > 0 {
			return fmt.Sprintf("Spread %d  (Old p.%d)", s.SpreadIndex, s.OldPageNumber)
		}
		return fmt.Sprintf("Spread %d  (New p.%d)", s.SpreadIndex, s.NewPageNumber)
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
