package main

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alberto-cerato/difolio/internal/cli"
	"github.com/alberto-cerato/difolio/internal/extract"
	"github.com/alberto-cerato/difolio/internal/testpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func fixedClock() time.Time {
	return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
}

func validatePDF(t *testing.T, path string) *pdfmodel.Context {
	t.Helper()
	conf := pdfmodel.NewStatelessConfiguration()
	conf.ValidationMode = pdfmodel.ValidationRelaxed
	if err := api.ValidateFile(context.Background(), path, conf, nil); err != nil {
		t.Fatalf("pdfcpu ValidateFile(%s) failed: %v", path, err)
	}
	pdfCtx, _, err := extract.OpenContext(context.Background(), path)
	if err != nil {
		t.Fatalf("OpenContext(%s) failed: %v", path, err)
	}
	return pdfCtx
}

func TestEndToEnd_IdenticalDocumentsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	docPath, err := testpdf.WriteFile(dir, "same.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Identical document text."}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	out1 := filepath.Join(dir, "out1.pdf")
	out2 := filepath.Join(dir, "out2.pdf")

	var stdout, stderr bytes.Buffer
	if code := cli.RunWithClock(context.Background(), []string{docPath, docPath, "-o", out1}, &stdout, &stderr, fixedClock); code != 0 {
		t.Fatalf("run 1 failed with code %d: %s", code, stderr.String())
	}
	if code := cli.RunWithClock(context.Background(), []string{docPath, docPath, "-o", out2}, &stdout, &stderr, fixedClock); code != 0 {
		t.Fatalf("run 2 failed with code %d: %s", code, stderr.String())
	}

	pdfCtx := validatePDF(t, out1)
	if pdfCtx.PageCount != 2 {
		t.Fatalf("PageCount = %d, want 2 (cover + 1 spread)", pdfCtx.PageCount)
	}

	// Summary cover page should display "0 changes found".
	p1Dict, _, _, err := pdfCtx.PageDict(context.Background(), 1, true)
	if err != nil {
		t.Fatal(err)
	}
	p1Stream, err := pdfCtx.XRefTable.PageContent(p1Dict, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p1Stream), "0 changes found") {
		t.Fatalf("expected '0 changes found' on summary cover page")
	}

	// Repeated runs with identical clock and inputs must produce identical decoded page streams.
	pdfCtx2 := validatePDF(t, out2)
	if pdfCtx.PageCount != pdfCtx2.PageCount {
		t.Fatalf("non-deterministic page counts: %d vs %d", pdfCtx.PageCount, pdfCtx2.PageCount)
	}
	for p := 1; p <= pdfCtx.PageCount; p++ {
		d1, _, _, err := pdfCtx.PageDict(context.Background(), p, true)
		if err != nil {
			t.Fatal(err)
		}
		d2, _, _, err := pdfCtx2.PageDict(context.Background(), p, true)
		if err != nil {
			t.Fatal(err)
		}
		s1, err := pdfCtx.XRefTable.PageContent(d1, p)
		if err != nil {
			t.Fatal(err)
		}
		s2, err := pdfCtx2.XRefTable.PageContent(d2, p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(s1, s2) {
			t.Fatalf("non-deterministic page %d content stream", p)
		}
	}
}

func TestEndToEnd_EdgeCasesRegressionSuite(t *testing.T) {
	dir := t.TempDir()

	// Covers: blank page, raster-only scanned page, Portrait vs Landscape (Letter vs A4),
	// multi-column academic page, and running header/footer change.
	oldPath, err := testpdf.WriteFile(dir, "old.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{Width: 612, Height: 792}, // Page 1: completely blank
			{
				Width:  612,
				Height: 792, // Page 2: raster-only scanned page
				Images: []testpdf.ImageItem{{X: 36, Y: 36, Width: 540, Height: 720, PixelW: 16, PixelH: 16, Color: color.RGBA{R: 200, G: 200, B: 200, A: 255}}},
			},
			{
				Width:  612,
				Height: 792, // Page 3: Portrait Letter
				Texts:  []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Portrait page content unchanged."}},
			},
			{
				Width:  612,
				Height: 792, // Page 4: Two-column academic + running footer
				Texts: []testpdf.TextItem{
					{X: 120, Y: 50, FontSize: 16, Text: "Academic Paper Title"},
					{X: 50, Y: 100, FontSize: 11, Text: "Left col line one"},
					{X: 50, Y: 114, FontSize: 11, Text: "Left col line two"},
					{X: 50, Y: 128, FontSize: 11, Text: "Left col line three"},
					{X: 340, Y: 100, FontSize: 11, Text: "Right col line one"},
					{X: 340, Y: 114, FontSize: 11, Text: "Right col line two"},
					{X: 340, Y: 128, FontSize: 11, Text: "Right col line three"},
					{X: 260, Y: 760, FontSize: 10, Text: "Page 4 of 10"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	newPath, err := testpdf.WriteFile(dir, "new.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{Width: 612, Height: 792}, // Blank page still blank
			{
				Width:  612,
				Height: 792, // Raster-only page visually changed
				Images: []testpdf.ImageItem{{X: 36, Y: 36, Width: 540, Height: 720, PixelW: 16, PixelH: 16, Color: color.RGBA{R: 200, G: 200, B: 200, A: 255}, Pattern: true}},
			},
			{
				Width:  842,
				Height: 595, // Landscape A4!
				Texts:  []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Portrait page content unchanged."}},
			},
			{
				Width:  612,
				Height: 792, // Two-column academic with only running footer updated
				Texts: []testpdf.TextItem{
					{X: 120, Y: 50, FontSize: 16, Text: "Academic Paper Title"},
					{X: 50, Y: 100, FontSize: 11, Text: "Left col line one"},
					{X: 50, Y: 114, FontSize: 11, Text: "Left col line two"},
					{X: 50, Y: 128, FontSize: 11, Text: "Left col line three"},
					{X: 340, Y: 100, FontSize: 11, Text: "Right col line one"},
					{X: 340, Y: 114, FontSize: 11, Text: "Right col line two"},
					{X: 340, Y: 128, FontSize: 11, Text: "Right col line three"},
					{X: 260, Y: 760, FontSize: 10, Text: "Page 4 of 11"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(dir, "edge.pdf")
	var stdout, stderr bytes.Buffer
	code := cli.RunWithClock(context.Background(), []string{oldPath, newPath, "-o", outPath, "--palette", "colorblind", "--show-shifts"}, &stdout, &stderr, fixedClock)
	if code != 0 {
		t.Fatalf("edge case run failed with code %d: %s", code, stderr.String())
	}

	pdfCtx := validatePDF(t, outPath)
	if pdfCtx.PageCount != 5 {
		t.Fatalf("PageCount = %d, want 5 (1 cover + 4 spreads)", pdfCtx.PageCount)
	}
}

func TestEndToEnd_20PagePerformanceTarget(t *testing.T) {
	// SC-009: Typical 20-page PDF comparison completes in under 5 seconds.
	dir := t.TempDir()
	const pages = 20
	oldPages := make([]testpdf.PageSpec, pages)
	newPages := make([]testpdf.PageSpec, pages)
	for i := 0; i < pages; i++ {
		pNum := i + 1
		txt := fmt.Sprintf("Page %d paragraph with several words for typical 20-page comparison benchmark.", pNum)
		oldPages[i] = testpdf.PageSpec{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: txt}}}
		if pNum%5 == 0 {
			txt = fmt.Sprintf("Page %d paragraph with updated words for typical 20-page comparison benchmark.", pNum)
		}
		newPages[i] = testpdf.PageSpec{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: txt}}}
	}

	oldPath, err := testpdf.WriteFile(dir, "old20.pdf", testpdf.DocumentSpec{Pages: oldPages})
	if err != nil {
		t.Fatal(err)
	}
	newPath, err := testpdf.WriteFile(dir, "new20.pdf", testpdf.DocumentSpec{Pages: newPages})
	if err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "diff20.pdf")

	start := time.Now()
	var stdout, stderr bytes.Buffer
	code := cli.RunWithClock(context.Background(), []string{oldPath, newPath, "-o", outPath}, &stdout, &stderr, fixedClock)
	elapsed := time.Since(start)
	if code != 0 {
		t.Fatalf("20-page run failed with code %d: %s", code, stderr.String())
	}
	if elapsed >= 5*time.Second {
		t.Fatalf("20-page comparison took %v, expected < 5s (SC-009)", elapsed)
	}

	pdfCtx := validatePDF(t, outPath)
	if pdfCtx.PageCount != 21 {
		t.Fatalf("PageCount = %d, want 21", pdfCtx.PageCount)
	}
}

func TestEndToEnd_DoesNotTouchUserConfigDir(t *testing.T) {
	// Regression test: pdfcpu's NewDefaultConfiguration() writes config.yml into
	// the user's OS config directory, causing panics on concurrent Windows runs
	// ("Access is denied") or read-only/unwritable config environments.
	if os.Getenv("DIFOLIO_STATELESS_SUBPROCESS") == "1" {
		dir := t.TempDir()
		oldPath, err := testpdf.WriteFile(dir, "old.pdf", testpdf.DocumentSpec{
			Pages: []testpdf.PageSpec{
				{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Version one."}}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		newPath, err := testpdf.WriteFile(dir, "new.pdf", testpdf.DocumentSpec{
			Pages: []testpdf.PageSpec{
				{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Version two."}}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		outPath := filepath.Join(dir, "diff.pdf")
		var stdout, stderr bytes.Buffer
		code := cli.RunWithClock(context.Background(), []string{oldPath, newPath, "-o", outPath}, &stdout, &stderr, fixedClock)
		if code != 0 {
			t.Fatalf("RunWithClock failed with code %d: %s", code, stderr.String())
		}
		pdfCtx := validatePDF(t, outPath)
		if pdfCtx.PageCount != 2 {
			t.Fatalf("PageCount = %d, want 2", pdfCtx.PageCount)
		}
		return
	}

	// Point all OS user config directory roots to a regular file so any attempt
	// by pdfcpu to create or update config.yml fails immediately.
	dir := t.TempDir()
	blockedPath := filepath.Join(dir, "blocked-config-root")
	if err := os.WriteFile(blockedPath, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestEndToEnd_DoesNotTouchUserConfigDir$")
	cmd.Env = append(os.Environ(),
		"DIFOLIO_STATELESS_SUBPROCESS=1",
		"XDG_CONFIG_HOME="+blockedPath,
		"HOME="+blockedPath,
		"APPDATA="+blockedPath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("difolio accessed user config dir or failed in stateless subprocess: %v\n%s", err, string(out))
	}
}

func TestEndToEnd_BookScale500PagesBoundedMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 500-page book-scale test in -short mode")
	}

	dir := t.TempDir()
	const basePages = 500
	oldPages := make([]testpdf.PageSpec, basePages)
	newPages := make([]testpdf.PageSpec, 0, basePages+2)

	for i := 0; i < basePages; i++ {
		pNum := i + 1
		baseText := fmt.Sprintf("Chapter %d section %d book-scale semantic comparison paragraph with stable prose across revisions.", (pNum/20)+1, pNum)
		oldPage := testpdf.PageSpec{
			Width:  612,
			Height: 792,
			Texts: []testpdf.TextItem{
				{X: 72, Y: 100, FontSize: 12, Text: baseText},
				{X: 72, Y: 130, FontSize: 11, Text: fmt.Sprintf("Secondary unchanged reference line on page %d.", pNum)},
			},
		}
		if pNum%25 == 0 {
			oldPage.Images = []testpdf.ImageItem{
				{X: 72, Y: 200, Width: 120, Height: 80, PixelW: 16, PixelH: 16, Color: color.RGBA{R: 40, G: 100, B: 200, A: 255}},
			}
		}
		oldPages[i] = oldPage

		newPage := oldPage
		if pNum%15 == 0 {
			newPage.Texts = []testpdf.TextItem{
				{X: 72, Y: 100, FontSize: 12, Text: fmt.Sprintf("Chapter %d section %d book-scale semantic comparison paragraph with revised prose across revisions.", (pNum/20)+1, pNum)},
				{X: 72, Y: 130, FontSize: 11, Text: fmt.Sprintf("Secondary unchanged reference line on page %d.", pNum)},
			}
		}
		newPages = append(newPages, newPage)

		if pNum == 150 || pNum == 350 {
			newPages = append(newPages, testpdf.PageSpec{
				Width:  612,
				Height: 792,
				Texts:  []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: fmt.Sprintf("Inserted appendix page after chapter marker %d.", pNum)}},
			})
		}
	}

	oldPath, err := testpdf.WriteFile(dir, "book-old.pdf", testpdf.DocumentSpec{Pages: oldPages})
	if err != nil {
		t.Fatal(err)
	}
	newPath, err := testpdf.WriteFile(dir, "book-new.pdf", testpdf.DocumentSpec{Pages: newPages})
	if err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "book-diff.pdf")

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()
	var stdout, stderr bytes.Buffer
	code := cli.RunWithClock(context.Background(), []string{oldPath, newPath, "-o", outPath}, &stdout, &stderr, fixedClock)
	elapsed := time.Since(start)
	if code != 0 {
		t.Fatalf("500-page book run failed with code %d: %s", code, stderr.String())
	}

	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	t.Logf("500-page comparison completed in %v (post-GC HeapAlloc=%.1f MB, HeapSys=%.1f MB)",
		elapsed, float64(after.HeapAlloc)/(1024*1024), float64(after.HeapSys)/(1024*1024))

	// Post-GC retained heap must stay well bounded (no leaked document/stream state).
	const maxRetainedMB = 64
	if after.HeapAlloc > maxRetainedMB*1024*1024 {
		t.Fatalf("post-GC HeapAlloc = %.1f MB, exceeds %d MB bound", float64(after.HeapAlloc)/(1024*1024), maxRetainedMB)
	}

	// Verify output PDF opens cleanly and contains paginated summary pages + all 502 spreads.
	pdfCtx, _, err := extract.OpenContext(context.Background(), outPath)
	if err != nil {
		t.Fatalf("OpenContext(%s) failed: %v", outPath, err)
	}
	if pdfCtx.PageCount < basePages+3 {
		t.Fatalf("PageCount = %d, want >= %d (paginated summary + 502 spreads)", pdfCtx.PageCount, basePages+3)
	}
}
