package layout

import (
	"strings"
	"testing"

	"github.com/alberto-cerato/difolio/internal/model"
)

func spanAt(x, y, w, fs float64, text string) model.TextSpan {
	return model.TextSpan{
		Text:      text,
		BBox:      model.Rect{X: x, Y: y - fs*0.8, Width: w, Height: fs},
		FontName:  "Helvetica",
		FontSize:  fs,
		BaselineY: y,
	}
}

func TestAnalyzePage_EmptyPage(t *testing.T) {
	p := AnalyzePage(model.Page{Number: 1, Width: 612, Height: 792}, "old")
	if len(p.Blocks) != 0 {
		t.Fatalf("expected 0 blocks on blank page, got %d", len(p.Blocks))
	}
}

func TestAnalyzePage_TwoColumnAcademicReadingOrder(t *testing.T) {
	// Title spans across the center gutter; body has two distinct columns (x=50..270 and x=330..550).
	spans := []model.TextSpan{
		spanAt(100, 60, 400, 16, "Full Width Paper Title"),
		// Left column lines
		spanAt(50, 110, 210, 11, "Left column first line"),
		spanAt(50, 124, 210, 11, "Left column second line"),
		spanAt(50, 138, 210, 11, "Left column third line"),
		spanAt(50, 152, 210, 11, "Left column fourth line"),
		// Right column lines at identical Y coordinates
		spanAt(340, 110, 210, 11, "Right column first line"),
		spanAt(340, 124, 210, 11, "Right column second line"),
		spanAt(340, 138, 210, 11, "Right column third line"),
		spanAt(340, 152, 210, 11, "Right column fourth line"),
	}

	page := AnalyzePage(model.Page{Number: 1, Width: 612, Height: 792, Spans: spans}, "old")
	if len(page.Blocks) != 3 {
		t.Fatalf("expected 3 blocks (title, left col, right col), got %d: %+v", len(page.Blocks), page.Blocks)
	}

	if page.Blocks[0].Text != "Full Width Paper Title" {
		t.Fatalf("block 0 = %q, want title", page.Blocks[0].Text)
	}
	if !strings.HasPrefix(page.Blocks[1].Text, "Left column first line") || strings.Contains(page.Blocks[1].Text, "Right column") {
		t.Fatalf("block 1 should contain only left column text, got %q", page.Blocks[1].Text)
	}
	if !strings.HasPrefix(page.Blocks[2].Text, "Right column first line") || strings.Contains(page.Blocks[2].Text, "Left column") {
		t.Fatalf("block 2 should contain only right column text, got %q", page.Blocks[2].Text)
	}
}

func TestAnalyzePage_ParagraphGrouping(t *testing.T) {
	spans := []model.TextSpan{
		spanAt(72, 100, 300, 12, "Paragraph one line one"),
		spanAt(72, 115, 300, 12, "Paragraph one line two"),
		// Vertical paragraph gap of 35pt
		spanAt(72, 150, 300, 12, "Paragraph two line one"),
		spanAt(72, 165, 300, 12, "Paragraph two line two"),
	}
	page := AnalyzePage(model.Page{Number: 1, Width: 612, Height: 792, Spans: spans}, "new")
	if len(page.Blocks) != 2 {
		t.Fatalf("expected 2 paragraph blocks, got %d", len(page.Blocks))
	}
	if page.Blocks[0].ID != "new:p1:b0" || page.Blocks[1].ID != "new:p1:b1" {
		t.Fatalf("unexpected block IDs: %q, %q", page.Blocks[0].ID, page.Blocks[1].ID)
	}
	if page.Blocks[0].NormalizedHash == "" || page.Blocks[0].NormalizedHash == page.Blocks[1].NormalizedHash {
		t.Fatalf("expected distinct non-empty hashes: %q vs %q", page.Blocks[0].NormalizedHash, page.Blocks[1].NormalizedHash)
	}
	if len(page.Spans) != 0 {
		t.Fatalf("AnalyzePage should release raw Spans after building Blocks, still retained %d spans", len(page.Spans))
	}
}

func TestAnalyzePage_FullWidthParagraphStaysUnifiedOnPageWithColumns(t *testing.T) {
	// Regression test: consecutive full-width prose lines on a page that also contains
	// a table or two-column section must stay grouped into a single TextBlock rather
	// than splitting into 1-line blocks (which breaks cross-page reflow matching).
	spans := []model.TextSpan{
		// 2-line full-width paragraph spanning across the center gutter
		spanAt(72, 100, 460, 11, "First line of a unified full width paragraph spanning the page."),
		spanAt(72, 114, 420, 11, "Second line of the exact same full width paragraph below it."),
		// Two-column section below (creates a detected gutter around x=306)
		spanAt(72, 200, 200, 11, "Left column row one"),
		spanAt(340, 200, 200, 11, "Right column row one"),
		spanAt(72, 214, 200, 11, "Left column row two"),
		spanAt(340, 214, 200, 11, "Right column row two"),
		spanAt(72, 228, 200, 11, "Left column row three"),
		spanAt(340, 228, 200, 11, "Right column row three"),
	}

	page := AnalyzePage(model.Page{Number: 1, Width: 612, Height: 792, Spans: spans}, "old")
	if len(page.Blocks) != 3 {
		t.Fatalf("expected 3 blocks (1 full-width paragraph + left col + right col), got %d: %+v", len(page.Blocks), page.Blocks)
	}
	if len(page.Blocks[0].Lines) != 2 {
		t.Fatalf("full-width paragraph split into %d lines in block 0, want 2 unified lines", len(page.Blocks[0].Lines))
	}
}

func TestAnalyzePage_LaTeXTwoColumnNarrow10ptGutter(t *testing.T) {
	// Standard LaTeX \documentclass[10pt,twocolumn]{article} uses \columnsep = 10pt.
	spans := []model.TextSpan{
		spanAt(72, 60, 468, 16, "Two Column LaTeX Paper Title"),
		// Left column: X=58..301 (width 243); Right column: X=311..554 (10pt gutter)
		spanAt(58, 120, 243, 10, "Left column first sentence ends here"),
		spanAt(58, 132, 243, 10, "Left column second sentence ends here"),
		spanAt(58, 144, 243, 10, "Left column third sentence ends here"),
		spanAt(311, 120, 243, 10, "Right column first sentence starts here"),
		spanAt(311, 132, 243, 10, "Right column second sentence starts here"),
		spanAt(311, 144, 243, 10, "Right column third sentence starts here"),
	}

	page := AnalyzePage(model.Page{Number: 1, Width: 612, Height: 792, Spans: spans}, "old")
	if len(page.Blocks) != 3 {
		t.Fatalf("expected 3 blocks (title, left col, right col) across 10pt LaTeX gutter, got %d: %+v", len(page.Blocks), page.Blocks)
	}
	if strings.Contains(page.Blocks[1].Text, "Right column") {
		t.Fatalf("left column block leaked right column text across 10pt gutter: %q", page.Blocks[1].Text)
	}
	if strings.Contains(page.Blocks[2].Text, "Left column") {
		t.Fatalf("right column block leaked left column text across 10pt gutter: %q", page.Blocks[2].Text)
	}
}

func TestAnalyzePage_TwoColumnStaggeredBaselinesWithFigures(t *testing.T) {
	// Regression test: in two-column LaTeX papers with embedded figures in the right
	// column, captions in the right column have baselines staggered 6-10pt from left
	// column text, so fewer than 3 rows share an identical Y baseline across columns.
	spans := []model.TextSpan{
		spanAt(72, 60, 468, 16, "Two Column Paper With Figures"),
		// Left column prose + numbered LaTeX headings (where "1" and "Introduction" have a 16pt gap)
		spanAt(58, 170, 8, 12, "1"),
		spanAt(82, 170, 95, 12, "Introduction"),
		spanAt(58, 200, 240, 10, "Left column paragraph line one"),
		spanAt(58, 214, 240, 10, "Left column paragraph line two"),
		spanAt(58, 228, 240, 10, "Left column paragraph line three"),
		spanAt(58, 380, 8, 12, "2"),
		spanAt(82, 380, 150, 12, "Architecture Overview"),
		spanAt(58, 408, 240, 10, "Left column section two body line one"),
		spanAt(58, 422, 240, 10, "Left column section two body line two"),
		spanAt(58, 500, 8, 12, "3"),
		spanAt(82, 500, 140, 12, "Reflow Stability"),
		// Right column figure captions (X=311..554), staggered Y baselines (390, 402, 590, 602)
		spanAt(311, 390, 240, 10, "Figure 1: Measured latency chart caption line one"),
		spanAt(311, 402, 120, 10, "caption line two."),
		spanAt(311, 590, 240, 10, "Figure 2: Unchanged control benchmark caption"),
		spanAt(311, 602, 120, 10, "second caption line."),
	}

	page := AnalyzePage(model.Page{Number: 1, Width: 612, Height: 792, Spans: spans}, "old")
	for _, b := range page.Blocks {
		if strings.Contains(b.Text, "Architecture Overview") && strings.Contains(b.Text, "Figure 1") {
			t.Fatalf("left column heading merged with right column caption: %q", b.Text)
		}
		if strings.Contains(b.Text, "Left column") && strings.Contains(b.Text, "Figure") {
			t.Fatalf("left column prose merged with right column caption: %q", b.Text)
		}
	}
}
