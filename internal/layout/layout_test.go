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
}
