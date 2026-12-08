package render

import (
	"context"
	"errors"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alberto-cerato/difolio/internal/diff"
	"github.com/alberto-cerato/difolio/internal/extract"
	"github.com/alberto-cerato/difolio/internal/layout"
	"github.com/alberto-cerato/difolio/internal/palette"
	"github.com/alberto-cerato/difolio/internal/testpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func fixedNow() time.Time {
	return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
}

func runPipeline(t *testing.T, oldSpec, newSpec testpdf.DocumentSpec, pal palette.Palette, opts Options) (string, diff.DiffResult) {
	t.Helper()
	dir := t.TempDir()
	oldPath, err := testpdf.WriteFile(dir, "old.pdf", oldSpec)
	if err != nil {
		t.Fatal(err)
	}
	newPath, err := testpdf.WriteFile(dir, "new.pdf", newSpec)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	oldRaw, err := extract.ExtractDocument(ctx, oldPath, "old")
	if err != nil {
		t.Fatal(err)
	}
	newRaw, err := extract.ExtractDocument(ctx, newPath, "new")
	if err != nil {
		t.Fatal(err)
	}
	oldDoc := layout.AnalyzeDocument(oldRaw, "old")
	newDoc := layout.AnalyzeDocument(newRaw, "new")

	res, err := diff.Compare(oldDoc, newDoc, diff.Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(dir, "out.pdf")
	if err := RenderPDF(ctx, res, oldPath, newPath, pal, opts, outPath); err != nil {
		t.Fatalf("RenderPDF failed: %v", err)
	}

	// Validate generated PDF structure via pdfcpu.
	conf := pdfmodel.NewDefaultConfiguration()
	conf.ValidationMode = pdfmodel.ValidationRelaxed
	if err := api.ValidateFile(ctx, outPath, conf, nil); err != nil {
		t.Fatalf("generated PDF failed pdfcpu validation: %v", err)
	}
	return outPath, res
}

func TestRenderPDF_SummaryLinksAndNoSummaryAndFeatures(t *testing.T) {
	oldSpec := testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Texts: []testpdf.TextItem{
					{X: 72, Y: 100, FontSize: 12, Text: "The quick brown fox jumps over the lazy dog in the quiet valley today"},
					{X: 72, Y: 200, FontSize: 12, Text: "Unchanged paragraph that will shift downward on page one."},
					{X: 72, Y: 300, FontSize: 12, Text: "Deleted paragraph removed in the new revision."},
				},
				Images: []testpdf.ImageItem{
					{X: 100, Y: 420, Width: 100, Height: 80, PixelW: 16, PixelH: 16, Color: color.RGBA{R: 10, G: 20, B: 200, A: 255}},
				},
			},
		},
	}
	newSpec := testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Texts: []testpdf.TextItem{
					{X: 72, Y: 100, FontSize: 12, Text: "The quick red fox leaps over the lazy dog in the quiet valley today"},
					{X: 72, Y: 150, FontSize: 12, Text: "Added paragraph inserted right above the shifted paragraph."},
					{X: 72, Y: 260, FontSize: 12, Text: "Unchanged paragraph that will shift downward on page one."},
				},
				Images: []testpdf.ImageItem{
					{X: 100, Y: 420, Width: 100, Height: 80, PixelW: 16, PixelH: 16, Color: color.RGBA{R: 10, G: 20, B: 200, A: 255}, Pattern: true},
				},
			},
			{
				Width:  792,
				Height: 612, // Landscape inserted page!
				Texts: []testpdf.TextItem{
					{X: 72, Y: 100, FontSize: 12, Text: "Brand new second landscape page."},
				},
			},
		},
	}

	// Default with Summary Cover Page, connectors, and colorblind cues check.
	outDefault, _ := runPipeline(t, oldSpec, newSpec, palette.Default(), Options{ShowShifts: true})
	pdfCtx, _, err := extract.OpenContext(context.Background(), outDefault)
	if err != nil {
		t.Fatal(err)
	}
	// Expect 2 aligned spreads + 1 Summary Cover Page = 3 pages.
	if pdfCtx.PageCount != 3 {
		t.Fatalf("default output PageCount = %d, want 3", pdfCtx.PageCount)
	}

	// Verify Page 1 has clickable /Subtype /Link annotations targeting Spread 1 & Spread 2.
	p1Dict, _, _, err := pdfCtx.PageDict(context.Background(), 1, true)
	if err != nil {
		t.Fatal(err)
	}
	annotsObj, ok := p1Dict.Find("Annots")
	if !ok {
		t.Fatalf("Summary Cover Page missing /Annots link annotations")
	}
	annotsArr, err := pdfCtx.XRefTable.DereferenceArray(annotsObj)
	if err != nil || len(annotsArr) != 2 {
		t.Fatalf("expected 2 clickable link annotations on Summary Cover Page, got %d (err=%v)", len(annotsArr), err)
	}
	for i, aObj := range annotsArr {
		ad, err := pdfCtx.XRefTable.DereferenceDict(aObj)
		if err != nil {
			t.Fatalf("annot %d deref failed: %v", i, err)
		}
		if st := ad.NameEntry("Subtype"); st == nil || *st != "Link" {
			t.Fatalf("annot %d Subtype = %v, want Link", i, st)
		}
		if _, hasDest := ad.Find("Dest"); !hasDest {
			t.Fatalf("annot %d missing /Dest target", i)
		}
	}

	// Verify Spread 1 content stream contains Multiply ExtGStates, IMG CHANGED, shift outline, and Bezier connector ('c').
	p2Dict, _, _, err := pdfCtx.PageDict(context.Background(), 2, true)
	if err != nil {
		t.Fatal(err)
	}
	p2Bytes, err := pdfCtx.XRefTable.PageContent(p2Dict, 2)
	if err != nil {
		t.Fatal(err)
	}
	p2Str := string(p2Bytes)
	for _, want := range []string{"/GSModFill gs", "/GSDelFill gs", "/GSAddFill gs", "/GSShift gs", "/GSConn gs", "IMG CHANGED", " c S Q"} {
		if !strings.Contains(p2Str, want) {
			t.Fatalf("spread 1 stream missing expected operator %q", want)
		}
	}

	// Verify Spread 2 renders PAGE ADDED placeholder on the left.
	p3Dict, _, _, err := pdfCtx.PageDict(context.Background(), 3, true)
	if err != nil {
		t.Fatal(err)
	}
	p3Bytes, err := pdfCtx.XRefTable.PageContent(p3Dict, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p3Bytes), "PAGE ADDED") {
		t.Fatalf("spread 2 missing PAGE ADDED placeholder label")
	}

	// Verify --no-summary and --no-connectors and --palette colorblind.
	outCB, _ := runPipeline(t, oldSpec, newSpec, palette.Colorblind(), Options{NoSummary: true, NoConnectors: true})
	cbCtx, _, err := extract.OpenContext(context.Background(), outCB)
	if err != nil {
		t.Fatal(err)
	}
	if cbCtx.PageCount != 2 {
		t.Fatalf("--no-summary PageCount = %d, want 2", cbCtx.PageCount)
	}
	cbP1Dict, _, _, err := cbCtx.PageDict(context.Background(), 1, true)
	if err != nil {
		t.Fatal(err)
	}
	cbP1Bytes, err := cbCtx.XRefTable.PageContent(cbP1Dict, 1)
	if err != nil {
		t.Fatal(err)
	}
	cbStr := string(cbP1Bytes)
	if strings.Contains(cbStr, "/GSConn gs") {
		t.Fatalf("--no-connectors should suppress /GSConn connectors")
	}
	for _, cue := range []string{"(+) Tj", "(-) Tj", "[3.0 3.0] 0 d", "[2.0 2.0] 0 d"} {
		if !strings.Contains(cbStr, cue) {
			t.Fatalf("colorblind spread missing redundant non-color cue %q", cue)
		}
	}
}

func TestValidateOutputPath_ProtectsInputsAndPreservesExistingOnError(t *testing.T) {
	dir := t.TempDir()
	oldPath, err := testpdf.WriteFile(dir, "old.pdf", testpdf.DocumentSpec{Pages: []testpdf.PageSpec{{Width: 612, Height: 792}}})
	if err != nil {
		t.Fatal(err)
	}
	newPath, err := testpdf.WriteFile(dir, "new.pdf", testpdf.DocumentSpec{Pages: []testpdf.PageSpec{{Width: 612, Height: 792}}})
	if err != nil {
		t.Fatal(err)
	}

	if err := ValidateOutputPath(oldPath, oldPath, newPath); !errors.Is(err, ErrOutputMatchesInput) {
		t.Fatalf("expected ErrOutputMatchesInput for oldPath, got %v", err)
	}
	if err := ValidateOutputPath(newPath, oldPath, newPath); !errors.Is(err, ErrOutputMatchesInput) {
		t.Fatalf("expected ErrOutputMatchesInput for newPath, got %v", err)
	}

	// Pre-existing output file must remain intact if WriteAtomic fails mid-write.
	existing := filepath.Join(dir, "existing.pdf")
	if err := os.WriteFile(existing, []byte("original-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeErr := WriteAtomic(existing, func(w io.Writer) error {
		_, _ = w.Write([]byte("partial"))
		return errors.New("simulated write failure")
	})
	if writeErr == nil {
		t.Fatalf("expected simulated error from WriteAtomic")
	}
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original-content" {
		t.Fatalf("pre-existing output was corrupted on failure: got %q", string(got))
	}
}
