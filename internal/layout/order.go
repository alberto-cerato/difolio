// Package layout reconstructs column-aware reading order, lines, and semantic text blocks.
package layout

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/alberto-cerato/difolio/internal/model"
)

type rawWord struct {
	text      string
	bbox      model.Rect
	fontSize  float64
	baselineY float64
}

type orderedBand struct {
	colIndex int
	lines    []model.TextLine
}

// buildOrderedBands converts raw TextSpans on a page into column-aware ordered line groups.
func buildOrderedBands(spans []model.TextSpan, pageWidth float64) []orderedBand {
	if len(spans) == 0 {
		return nil
	}

	words := spansToWords(spans)
	if len(words) == 0 {
		return nil
	}

	// Merge adjacent fragments that belong to the same word (e.g., kerning splits in TJ).
	words = mergeWordFragments(words)

	// Group into preliminary horizontal clusters to identify full-width spanning lines
	// (titles, headers, footers) vs. multi-column body bands.
	medianFS := computeMedianFontSize(words)
	if medianFS <= 0 {
		medianFS = 12
	}

	// Sort all words top-to-bottom, left-to-right.
	sort.Slice(words, func(i, j int) bool {
		if math.Abs(words[i].baselineY-words[j].baselineY) > medianFS*0.4 {
			return words[i].baselineY < words[j].baselineY
		}
		return words[i].bbox.X < words[j].bbox.X
	})

	// Detect candidate vertical column gutters across the page.
	gutters := detectColumnGutters(words, pageWidth, medianFS)
	if len(gutters) == 0 {
		lines := clusterLines(words, medianFS)
		if len(lines) == 0 {
			return nil
		}
		return []orderedBand{{colIndex: 0, lines: lines}}
	}

	// Partition words into vertical bands separated by full-width spanning lines
	// (lines that cross one of the detected gutters).
	rawRows := groupBaselineRows(words, medianFS)
	var result []orderedBand
	var colBuf []rawWord

	flushColBuf := func() {
		if len(colBuf) == 0 {
			return
		}
		cols := splitWordsByGutters(colBuf, gutters)
		for colIdx, colWords := range cols {
			if len(colWords) == 0 {
				continue
			}
			lines := clusterLines(colWords, medianFS)
			if len(lines) > 0 {
				result = append(result, orderedBand{
					colIndex: colIdx,
					lines:    lines,
				})
			}
		}
		colBuf = colBuf[:0]
	}

	for _, row := range rawRows {
		if rowCrossesGutter(row, gutters, medianFS) {
			flushColBuf()
			lines := clusterLines(row, medianFS)
			if len(lines) > 0 {
				result = append(result, orderedBand{
					colIndex: 0,
					lines:    lines,
				})
			}
		} else {
			colBuf = append(colBuf, row...)
		}
	}
	flushColBuf()
	return result
}

// spansToWords splits TextSpans on whitespace into individual positioned words,
// interpolating horizontal bounding boxes proportionally when a span holds multiple words.
func spansToWords(spans []model.TextSpan) []rawWord {
	var out []rawWord
	for _, sp := range spans {
		if sp.BBox.IsEmpty() || strings.TrimSpace(sp.Text) == "" {
			continue
		}
		runes := []rune(sp.Text)
		totalWeight := 0.0
		weights := make([]float64, len(runes))
		for i, r := range runes {
			w := runeWeight(r)
			weights[i] = w
			totalWeight += w
		}
		if totalWeight <= 0 {
			continue
		}

		// Walk rune runs separated by whitespace.
		cumW := 0.0
		for i := 0; i < len(runes); {
			if unicode.IsSpace(runes[i]) {
				cumW += weights[i]
				i++
				continue
			}
			startW := cumW
			startIdx := i
			for i < len(runes) && !unicode.IsSpace(runes[i]) {
				cumW += weights[i]
				i++
			}
			endW := cumW
			wordText := string(runes[startIdx:i])
			x0 := sp.BBox.X + sp.BBox.Width*(startW/totalWeight)
			x1 := sp.BBox.X + sp.BBox.Width*(endW/totalWeight)
			w := math.Max(x1-x0, 0.5)
			fs := sp.FontSize
			if fs <= 0 {
				fs = sp.BBox.Height
			}
			out = append(out, rawWord{
				text:      wordText,
				bbox:      model.Rect{X: x0, Y: sp.BBox.Y, Width: w, Height: sp.BBox.Height},
				fontSize:  fs,
				baselineY: sp.BaselineY,
			})
		}
	}
	return out
}

func runeWeight(r rune) float64 {
	if unicode.IsSpace(r) {
		return 0.45
	}
	switch r {
	case 'i', 'l', 'I', '!', '.', ',', ':', ';', '|', '\'':
		return 0.45
	case 'f', 'j', 'r', 't', '-', '(', ')':
		return 0.60
	case 'm', 'w', 'M', 'W':
		return 1.35
	default:
		if unicode.IsUpper(r) {
			return 1.10
		}
		return 1.0
	}
}

func mergeWordFragments(words []rawWord) []rawWord {
	if len(words) <= 1 {
		return words
	}
	sorted := make([]rawWord, len(words))
	copy(sorted, words)
	sort.Slice(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].baselineY-sorted[j].baselineY) > 2.0 {
			return sorted[i].baselineY < sorted[j].baselineY
		}
		return sorted[i].bbox.X < sorted[j].bbox.X
	})

	merged := make([]rawWord, 0, len(sorted))
	merged = append(merged, sorted[0])
	for i := 1; i < len(sorted); i++ {
		cur := sorted[i]
		last := &merged[len(merged)-1]
		sameLine := math.Abs(cur.baselineY-last.baselineY) <= math.Max(last.fontSize, cur.fontSize)*0.35
		gap := cur.bbox.X - last.bbox.Right()
		// Tight kerning gap (< 0.18*fs) within the same word gets stitched together.
		if sameLine && gap >= -last.fontSize*0.3 && gap < math.Min(last.fontSize, cur.fontSize)*0.18 {
			last.text += cur.text
			last.bbox = last.bbox.Union(cur.bbox)
		} else {
			merged = append(merged, cur)
		}
	}
	return merged
}

func computeMedianFontSize(words []rawWord) float64 {
	if len(words) == 0 {
		return 12
	}
	sizes := make([]float64, 0, len(words))
	for _, w := range words {
		if w.fontSize > 0 {
			sizes = append(sizes, w.fontSize)
		}
	}
	if len(sizes) == 0 {
		return 12
	}
	sort.Float64s(sizes)
	return sizes[len(sizes)/2]
}

// detectColumnGutters uses horizontal projection profiling to locate interior vertical
// whitespace channels that separate multi-column text regions.
func detectColumnGutters(words []rawWord, pageWidth, medianFS float64) []float64 {
	if len(words) < 6 || pageWidth <= 0 {
		return nil
	}

	// Build baseline rows first to count how many distinct rows support a vertical gutter.
	rows := groupBaselineRows(words, medianFS)
	if len(rows) < 3 {
		return nil
	}

	// Ignore full-width single-segment rows (titles/headers) when computing gutter occupancy,
	// focusing on rows with at least 2 horizontally separated segments.
	bins := int(math.Ceil(pageWidth))
	if bins < 20 {
		return nil
	}
	occ := make([]int, bins)
	multiSegRows := 0
	for _, row := range rows {
		// Merge words on the row that are closer than 2.0*medianFS into horizontal segments.
		segs := rowSegments(row, medianFS*2.0)
		if len(segs) < 2 {
			continue
		}
		multiSegRows++
		for _, seg := range segs {
			x0 := clampInt(int(math.Floor(seg.X)), 0, bins-1)
			x1 := clampInt(int(math.Ceil(seg.Right())), 0, bins-1)
			for x := x0; x <= x1; x++ {
				occ[x]++
			}
		}
	}

	// Require at least 3 multi-column rows to declare column gutters.
	if multiSegRows < 3 {
		return nil
	}

	minGutterW := math.Max(12.0, medianFS*1.5)
	minMargin := pageWidth * 0.15
	maxMargin := pageWidth * 0.85

	var gutters []float64
	inGap := false
	gapStart := 0
	for x := int(minMargin); x <= int(maxMargin) && x < bins; x++ {
		if occ[x] == 0 {
			if !inGap {
				inGap = true
				gapStart = x
			}
		} else {
			if inGap {
				gapW := float64(x - gapStart)
				if gapW >= minGutterW {
					mid := float64(gapStart) + gapW/2.0
					if hasContentOnBothSides(words, mid) {
						gutters = append(gutters, mid)
					}
				}
				inGap = false
			}
		}
	}
	return gutters
}

func rowSegments(row []rawWord, maxGap float64) []model.Rect {
	if len(row) == 0 {
		return nil
	}
	sorted := make([]rawWord, len(row))
	copy(sorted, row)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].bbox.X < sorted[j].bbox.X
	})
	segs := []model.Rect{sorted[0].bbox}
	for i := 1; i < len(sorted); i++ {
		last := &segs[len(segs)-1]
		if sorted[i].bbox.X-last.Right() <= maxGap {
			*last = last.Union(sorted[i].bbox)
		} else {
			segs = append(segs, sorted[i].bbox)
		}
	}
	return segs
}

func hasContentOnBothSides(words []rawWord, x float64) bool {
	left, right := 0, 0
	for _, w := range words {
		if w.bbox.Right() <= x {
			left++
		} else if w.bbox.X >= x {
			right++
		}
	}
	return left >= 3 && right >= 3
}

func rowCrossesGutter(row []rawWord, gutters []float64, medianFS float64) bool {
	segs := rowSegments(row, medianFS*2.0)
	for _, seg := range segs {
		for _, gx := range gutters {
			if seg.X < gx && seg.Right() > gx {
				return true
			}
		}
	}
	return false
}

func splitWordsByGutters(words []rawWord, gutters []float64) [][]rawWord {
	cols := make([][]rawWord, len(gutters)+1)
	for _, w := range words {
		cx := w.bbox.Center().X
		idx := 0
		for _, gx := range gutters {
			if cx > gx {
				idx++
			}
		}
		cols[idx] = append(cols[idx], w)
	}
	return cols
}

func groupBaselineRows(words []rawWord, medianFS float64) [][]rawWord {
	if len(words) == 0 {
		return nil
	}
	sorted := make([]rawWord, len(words))
	copy(sorted, words)
	sort.Slice(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].baselineY-sorted[j].baselineY) > 0.5 {
			return sorted[i].baselineY < sorted[j].baselineY
		}
		return sorted[i].bbox.X < sorted[j].bbox.X
	})

	tol := math.Max(2.0, medianFS*0.45)
	var rows [][]rawWord
	cur := []rawWord{sorted[0]}
	curY := sorted[0].baselineY
	for i := 1; i < len(sorted); i++ {
		if math.Abs(sorted[i].baselineY-curY) <= tol {
			cur = append(cur, sorted[i])
		} else {
			rows = append(rows, cur)
			cur = []rawWord{sorted[i]}
			curY = sorted[i].baselineY
		}
	}
	rows = append(rows, cur)
	return rows
}

func clusterLines(words []rawWord, medianFS float64) []model.TextLine {
	rows := groupBaselineRows(words, medianFS)
	lines := make([]model.TextLine, 0, len(rows))
	for _, row := range rows {
		sort.Slice(row, func(i, j int) bool {
			return row[i].bbox.X < row[j].bbox.X
		})
		lineWords := make([]model.Word, 0, len(row))
		parts := make([]string, 0, len(row))
		var union model.Rect
		fsSum := 0.0
		for idx, rw := range row {
			norm := normalizeToken(rw.text)
			lineWords = append(lineWords, model.Word{
				Text:       rw.text,
				Normalized: norm,
				BBox:       rw.bbox,
				LineIndex:  idx,
			})
			parts = append(parts, rw.text)
			union = union.Union(rw.bbox)
			fsSum += rw.fontSize
		}
		avgFS := medianFS
		if len(row) > 0 {
			avgFS = fsSum / float64(len(row))
		}
		lines = append(lines, model.TextLine{
			Words:    lineWords,
			Text:     strings.Join(parts, " "),
			BBox:     union,
			FontSize: avgFS,
		})
	}
	return lines
}

func normalizeToken(s string) string {
	return strings.TrimSpace(s)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
