package layout

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/alberto-cerato/difolio/internal/model"
)

// AnalyzeDocument runs column-aware reading-order and paragraph-block analysis
// across all pages of doc, returning a copy with Page.Blocks populated.
func AnalyzeDocument(doc model.Document, side string) model.Document {
	out := doc
	out.Pages = make([]model.Page, len(doc.Pages))
	for i, p := range doc.Pages {
		out.Pages[i] = AnalyzePage(p, side)
	}
	return out
}

// AnalyzePage reconstructs column-aware reading order and semantic TextBlocks for a single page.
// Text spans that fall inside extracted VisualAsset bounding boxes (such as labels inside vector
// diagrams or overlaid on images) are excluded from prose diffing so IMG ADDED / IMG REMOVED
// figures never receive body-text highlights or strikethroughs.
func AnalyzePage(page model.Page, side string) model.Page {
	out := page
	// Raw spans are consumed during block construction and never needed downstream;
	// release them immediately to keep peak memory bounded on 500+ page documents.
	out.Spans = nil
	if len(page.Spans) == 0 {
		out.Blocks = nil
		return out
	}

	proseSpans := filterSpansOutsideAssets(page.Spans, page.Assets)
	if len(proseSpans) == 0 {
		out.Blocks = nil
		return out
	}

	bands := buildOrderedBands(proseSpans, page.Width)
	if len(bands) == 0 {
		out.Blocks = nil
		return out
	}

	var blocks []model.TextBlock
	for _, band := range bands {
		grouped := groupLinesIntoBlocks(band.lines, band.colIndex, page.Number)
		blocks = append(blocks, grouped...)
	}

	for idx := range blocks {
		blocks[idx].ID = fmt.Sprintf("%s:p%d:b%d", side, page.Number, idx)
	}
	out.Blocks = blocks
	return out
}

func filterSpansOutsideAssets(spans []model.TextSpan, assets []model.VisualAsset) []model.TextSpan {
	if len(assets) == 0 {
		return spans
	}
	out := make([]model.TextSpan, 0, len(spans))
	for _, sp := range spans {
		if isSpanInsideAnyAsset(sp, assets) {
			continue
		}
		out = append(out, sp)
	}
	return out
}

func isSpanInsideAnyAsset(sp model.TextSpan, assets []model.VisualAsset) bool {
	if sp.BBox.IsEmpty() {
		return false
	}
	c := sp.BBox.Center()
	for _, a := range assets {
		if a.BBox.IsEmpty() {
			continue
		}
		exp := a.BBox.Expand(2.0)
		if c.X >= exp.X && c.X <= exp.Right() && c.Y >= exp.Y && c.Y <= exp.Bottom() {
			return true
		}
	}
	return false
}

func groupLinesIntoBlocks(lines []model.TextLine, colIndex, pageNumber int) []model.TextBlock {
	if len(lines) == 0 {
		return nil
	}

	medianH := medianLineHeight(lines)
	if medianH <= 0 {
		medianH = 12
	}

	var blocks []model.TextBlock
	cur := []model.TextLine{lines[0]}

	flush := func() {
		if len(cur) == 0 {
			return
		}
		blocks = append(blocks, buildTextBlock(cur, colIndex, pageNumber))
		cur = nil
	}

	for i := 1; i < len(lines); i++ {
		prev := cur[len(cur)-1]
		next := lines[i]

		verticalGap := next.BBox.Y - prev.BBox.Bottom()
		fontRatio := fontSizeRatio(prev.FontSize, next.FontSize)
		baselineStep := next.BBox.Y - prev.BBox.Y

		// Start a new block on clear vertical paragraph spacing, major font-size transition,
		// or backwards jump.
		gapThreshold := math.Max(medianH*0.85, prev.FontSize*0.85)
		stepThreshold := math.Max(medianH*1.85, prev.FontSize*1.85)
		if verticalGap > gapThreshold || baselineStep > stepThreshold || baselineStep < -2.0 || fontRatio > 1.35 {
			flush()
			cur = []model.TextLine{next}
			continue
		}
		cur = append(cur, next)
	}
	flush()
	return blocks
}

func buildTextBlock(lines []model.TextLine, colIndex, pageNumber int) model.TextBlock {
	parts := make([]string, 0, len(lines))
	var union model.Rect
	for _, ln := range lines {
		parts = append(parts, ln.Text)
		union = union.Union(ln.BBox)
	}
	joined := normalizeWhitespace(strings.Join(parts, " "))
	sum := sha256.Sum256([]byte(joined))
	return model.TextBlock{
		PageNumber:     pageNumber,
		ColumnIndex:    colIndex,
		Lines:          lines,
		Text:           joined,
		NormalizedHash: hex.EncodeToString(sum[:]),
		BBox:           union,
	}
}

func medianLineHeight(lines []model.TextLine) float64 {
	hs := make([]float64, 0, len(lines))
	for _, ln := range lines {
		if ln.BBox.Height > 0 {
			hs = append(hs, ln.BBox.Height)
		}
	}
	if len(hs) == 0 {
		return 12
	}
	sort.Float64s(hs)
	return hs[len(hs)/2]
}

func fontSizeRatio(a, b float64) float64 {
	if a <= 0 || b <= 0 {
		return 1.0
	}
	if a > b {
		return a / b
	}
	return b / a
}

func normalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
