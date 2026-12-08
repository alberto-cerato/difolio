package render

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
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
	conf := pdfmodel.NewStatelessConfiguration()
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

	// Default with Summary Cover Page, shift outlines, and explicit --show-connectors enabled.
	outWithConn, _ := runPipeline(t, oldSpec, newSpec, palette.Default(), Options{ShowShifts: true, ShowConnectors: true})
	pdfCtx, _, err := extract.OpenContext(context.Background(), outWithConn)
	if err != nil {
		t.Fatal(err)
	}
	// Expect 2 aligned spreads + 1 Summary Cover Page = 3 pages.
	if pdfCtx.PageCount != 3 {
		t.Fatalf("default output PageCount = %d, want 3", pdfCtx.PageCount)
	}

	// Verify Page 1 includes the Visual Legend and clickable /Subtype /Link annotations targeting Spread 1 & Spread 2.
	p1Dict, _, _, err := pdfCtx.PageDict(context.Background(), 1, true)
	if err != nil {
		t.Fatal(err)
	}
	p1Bytes, err := pdfCtx.XRefTable.PageContent(p1Dict, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p1Bytes), "Visual Legend") {
		t.Fatalf("Summary Cover Page missing Visual Legend section")
	}
	annotsObj, ok := p1Dict.Find("Annots")
	if !ok {
		t.Fatalf("Summary Cover Page missing /Annots link annotations")
	}
	annotsArr, err := pdfCtx.XRefTable.DereferenceArray(annotsObj)
	if err != nil || len(annotsArr) != 3 {
		t.Fatalf("expected 3 clickable link annotations on Summary Cover Page (1 issues URI + 2 spread links), got %d (err=%v)", len(annotsArr), err)
	}
	uriLinks, destLinks := 0, 0
	for i, aObj := range annotsArr {
		ad, err := pdfCtx.XRefTable.DereferenceDict(aObj)
		if err != nil {
			t.Fatalf("annot %d deref failed: %v", i, err)
		}
		if st := ad.NameEntry("Subtype"); st == nil || *st != "Link" {
			t.Fatalf("annot %d Subtype = %v, want Link", i, st)
		}
		if aEntry, hasAction := ad.Find("A"); hasAction {
			actionDict, err := pdfCtx.XRefTable.DereferenceDict(aEntry)
			if err != nil {
				t.Fatalf("annot %d /A deref failed: %v", i, err)
			}
			if sName := actionDict.NameEntry("S"); sName == nil || *sName != "URI" {
				t.Fatalf("annot %d /A /S = %v, want URI", i, sName)
			}
			if uri := actionDict.StringEntry("URI"); uri == nil || *uri != DefaultIssuesURL {
				t.Fatalf("annot %d /A /URI = %v, want %q", i, uri, DefaultIssuesURL)
			}
			uriLinks++
		} else if _, hasDest := ad.Find("Dest"); hasDest {
			destLinks++
		} else {
			t.Fatalf("annot %d missing both /Dest and /A action", i)
		}
	}
	if uriLinks != 1 || destLinks != 2 {
		t.Fatalf("summary links = (%d URI, %d Dest), want (1 URI, 2 Dest)", uriLinks, destLinks)
	}

	// Verify Spread 1 content stream contains word-level Deletion/Addition Multiply ExtGStates,
	// IMG CHANGED, shift outline, and Bezier connector ('c'), and omits yellow macro fill (/GSModFill).
	p2Dict, _, _, err := pdfCtx.PageDict(context.Background(), 2, true)
	if err != nil {
		t.Fatal(err)
	}
	p2Bytes, err := pdfCtx.XRefTable.PageContent(p2Dict, 2)
	if err != nil {
		t.Fatal(err)
	}
	p2Str := string(p2Bytes)
	if strings.Contains(p2Str, "/GSModFill gs") {
		t.Fatalf("spread 1 should not draw yellow macro modification fill (/GSModFill gs)")
	}
	for _, want := range []string{"/GSDelFill gs", "/GSAddFill gs", "/GSShift gs", "/GSConn gs", "IMG CHANGED", " c S Q", "(+) Tj", "(-) Tj", "[2.0 2.0] 0 d"} {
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

	// Verify default (ShowConnectors=false) omits connectors, --no-summary omits cover, and --palette colorblind renders cues.
	outCB, _ := runPipeline(t, oldSpec, newSpec, palette.Colorblind(), Options{NoSummary: true})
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
		t.Fatalf("gutter connectors should be off by default")
	}
	for _, cue := range []string{"(+) Tj", "(-) Tj", "[2.0 2.0] 0 d"} {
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

func TestRenderPDF_PreservesFormXObjectIndirectResources(t *testing.T) {
	spec := testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Texts: []testpdf.TextItem{
					{X: 72, Y: 100, FontSize: 12, Text: "Visible source page text must retain its Font resource"},
				},
				Images: []testpdf.ImageItem{
					{X: 100, Y: 200, Width: 100, Height: 60, PixelW: 8, PixelH: 8, Color: color.RGBA{R: 50, G: 100, B: 150, A: 255}},
				},
			},
		},
	}

	outPath, _ := runPipeline(t, spec, spec, palette.Default(), Options{NoSummary: true})
	pdfCtx, _, err := extract.OpenContext(context.Background(), outPath)
	if err != nil {
		t.Fatal(err)
	}

	_, _, inh, err := pdfCtx.PageDict(context.Background(), 1, true)
	if err != nil {
		t.Fatal(err)
	}
	xobjObj, ok := inh.Resources.Find("XObject")
	if !ok {
		t.Fatalf("spread page missing /XObject resources")
	}
	xobjDict, err := pdfCtx.XRefTable.DereferenceDict(xobjObj)
	if err != nil {
		t.Fatal(err)
	}

	for _, side := range []string{"LeftPage", "RightPage"} {
		formObj, ok := xobjDict.Find(side)
		if !ok {
			t.Fatalf("spread missing %s Form XObject", side)
		}
		formSD, _, err := pdfCtx.XRefTable.DereferenceStreamDict(formObj)
		if err != nil || formSD == nil {
			t.Fatalf("dereference %s Form XObject failed: %v", side, err)
		}
		resObj, ok := formSD.Dict.Find("Resources")
		if !ok {
			t.Fatalf("%s Form XObject missing /Resources", side)
		}
		resDict, err := pdfCtx.XRefTable.DereferenceDict(resObj)
		if err != nil {
			t.Fatal(err)
		}
		fontObj, ok := resDict.Find("Font")
		if !ok {
			t.Fatalf("%s Form XObject /Resources missing /Font", side)
		}
		fontDict, err := pdfCtx.XRefTable.DereferenceDict(fontObj)
		if err != nil {
			t.Fatal(err)
		}
		if len(fontDict) == 0 {
			t.Fatalf("%s Form XObject /Font dictionary is empty — indirect font references were dropped during cloning", side)
		}
		f1Obj, ok := fontDict.Find("F1")
		if !ok {
			t.Fatalf("%s Form XObject /Font missing /F1: %v", side, fontDict)
		}
		f1Dict, err := pdfCtx.XRefTable.DereferenceDict(f1Obj)
		if err != nil || f1Dict == nil || f1Dict.NameEntry("BaseFont") == nil {
			t.Fatalf("%s Form XObject /F1 did not resolve to a valid Font dict: err=%v dict=%v", side, err, f1Dict)
		}

		subXObj, ok := resDict.Find("XObject")
		if !ok {
			t.Fatalf("%s Form XObject /Resources missing nested /XObject for embedded image", side)
		}
		subXDict, err := pdfCtx.XRefTable.DereferenceDict(subXObj)
		if err != nil || len(subXDict) == 0 {
			t.Fatalf("%s Form XObject nested /XObject is empty — indirect image references were dropped", side)
		}
	}
}

func TestRenderPDF_VectorDiagramLabelsDoNotGetTextHighlights(t *testing.T) {
	// A 2-box vector diagram with text labels inside its boxes.
	diagramOps := "0.8 w 100 500 100 60 re S 205 500 100 60 re S"
	oldSpec := testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Paths:  []testpdf.PathItem{{RawOps: diagramOps}},
				Texts: []testpdf.TextItem{
					{X: 115, Y: 265, FontSize: 10, Text: "BoxAlpha"},
					{X: 220, Y: 265, FontSize: 10, Text: "BoxBeta"},
					{X: 100, Y: 340, FontSize: 11, Text: "Figura 1.1: Sample removed diagram."},
				},
			},
		},
	}
	newSpec := testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Paths:  []testpdf.PathItem{{RawOps: "0.8 w 100 200 80 60 re S 185 200 80 60 re S 270 200 80 60 re S"}},
				Texts: []testpdf.TextItem{
					{X: 110, Y: 565, FontSize: 10, Text: "AddedBoxOne"},
					{X: 195, Y: 565, FontSize: 10, Text: "AddedBoxTwo"},
					{X: 280, Y: 565, FontSize: 10, Text: "AddedBoxThree"},
					{X: 100, Y: 340, FontSize: 11, Text: "Figura 1.1: Sample removed diagram."},
				},
			},
		},
	}

	_, res := runPipeline(t, oldSpec, newSpec, palette.Default(), Options{NoSummary: true})
	sp := res.Spreads[0]

	if len(sp.AssetChanges) != 2 {
		t.Fatalf("expected 2 asset changes (IMG REMOVED + IMG ADDED), got %d: %+v", len(sp.AssetChanges), sp.AssetChanges)
	}
	if len(sp.Deletions) != 0 {
		t.Fatalf("IMG REMOVED diagram labels must not produce text Deletions/strikethroughs, got %d deletions", len(sp.Deletions))
	}
	if len(sp.Additions) != 0 {
		t.Fatalf("IMG ADDED diagram labels must not produce text Additions/green highlights, got %d additions", len(sp.Additions))
	}

	// Editing only an interior label inside an otherwise identical vector diagram must trigger IMG CHANGED.
	editedSpec := testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Paths:  []testpdf.PathItem{{RawOps: diagramOps}},
				Texts: []testpdf.TextItem{
					{X: 115, Y: 265, FontSize: 10, Text: "BoxAlpha"},
					{X: 220, Y: 265, FontSize: 10, Text: "BoxGamma"},
					{X: 100, Y: 340, FontSize: 11, Text: "Figura 1.1: Sample removed diagram."},
				},
			},
		},
	}
	_, editedRes := runPipeline(t, oldSpec, editedSpec, palette.Default(), Options{NoSummary: true})
	if len(editedRes.Spreads[0].AssetChanges) != 1 || editedRes.Spreads[0].AssetChanges[0].Badge != "IMG CHANGED" {
		t.Fatalf("editing an interior diagram label should trigger IMG CHANGED, got %+v", editedRes.Spreads[0].AssetChanges)
	}
}

func TestPaginateChangedRows(t *testing.T) {
	makeRows := func(n int) []changedSpreadRow {
		rows := make([]changedSpreadRow, n)
		for i := range rows {
			rows[i] = changedSpreadRow{spread: diff.SpreadDiff{SpreadIndex: i + 1}}
		}
		return rows
	}

	cases := []struct {
		name      string
		total     int
		firstCap  int
		contCap   int
		wantSizes []int
	}{
		{name: "fits on page 1", total: 5, firstCap: 10, contCap: 20, wantSizes: []int{5}},
		{name: "exact fit on page 1", total: 10, firstCap: 10, contCap: 20, wantSizes: []int{10}},
		{name: "spills by 1 onto page 2", total: 11, firstCap: 10, contCap: 20, wantSizes: []int{10, 1}},
		{name: "spans 3 pages", total: 55, firstCap: 18, contCap: 25, wantSizes: []int{18, 25, 12}},
		{name: "guards non-positive capacities", total: 3, firstCap: 0, contCap: -2, wantSizes: []int{1, 1, 1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chunks := paginateChangedRows(makeRows(tc.total), tc.firstCap, tc.contCap)
			if len(chunks) != len(tc.wantSizes) {
				t.Fatalf("got %d chunks, want %d", len(chunks), len(tc.wantSizes))
			}
			seen := 0
			for i, ch := range chunks {
				if len(ch) != tc.wantSizes[i] {
					t.Errorf("chunk %d len = %d, want %d", i, len(ch), tc.wantSizes[i])
				}
				for _, r := range ch {
					seen++
					if r.spread.SpreadIndex != seen {
						t.Errorf("row order mismatch: got SpreadIndex %d, want %d", r.spread.SpreadIndex, seen)
					}
				}
			}
		})
	}
}

func TestRenderPDF_SummaryCoverPagination(t *testing.T) {
	const totalSpreads = 55
	oldPages := make([]testpdf.PageSpec, totalSpreads)
	newPages := make([]testpdf.PageSpec, totalSpreads)
	for i := 0; i < totalSpreads; i++ {
		p := i + 1
		oldPages[i] = testpdf.PageSpec{
			Width:  612,
			Height: 792,
			Texts:  []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: fmt.Sprintf("Chapter %d original specification statement with baseline value %d.", p, p)}},
		}
		newPages[i] = testpdf.PageSpec{
			Width:  612,
			Height: 792,
			Texts:  []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: fmt.Sprintf("Chapter %d revised specification statement with updated value %d.", p, p+100)}},
		}
	}

	outPath, _ := runPipeline(t, testpdf.DocumentSpec{Pages: oldPages}, testpdf.DocumentSpec{Pages: newPages}, palette.Default(), Options{})
	pdfCtx, _, err := extract.OpenContext(context.Background(), outPath)
	if err != nil {
		t.Fatal(err)
	}

	summaryPages := pdfCtx.PageCount - totalSpreads
	if summaryPages < 2 {
		t.Fatalf("expected >= 2 summary cover pages for %d changed spreads, got %d (total PageCount=%d)", totalSpreads, summaryPages, pdfCtx.PageCount)
	}

	// Build expected object numbers for each spread page (spread 1..55).
	wantSpreadObjNrs := make([]int, totalSpreads)
	for i := 0; i < totalSpreads; i++ {
		spreadPageNum := summaryPages + i + 1
		_, ref, _, err := pdfCtx.PageDict(context.Background(), spreadPageNum, false)
		if err != nil || ref == nil {
			t.Fatalf("resolve spread page %d ref failed: %v", spreadPageNum, err)
		}
		wantSpreadObjNrs[i] = ref.ObjectNumber.Value()
	}

	// Inspect every summary page: collect all /Link annotations and verify headers/footers.
	var gotDestObjNrs []int
	for p := 1; p <= summaryPages; p++ {
		pDict, _, _, err := pdfCtx.PageDict(context.Background(), p, true)
		if err != nil {
			t.Fatalf("PageDict(%d) failed: %v", p, err)
		}
		content, err := pdfCtx.XRefTable.PageContent(pDict, p)
		if err != nil {
			t.Fatalf("PageContent(%d) failed: %v", p, err)
		}
		body := string(content)

		if strings.Contains(body, "more changed spreads") {
			t.Fatalf("summary page %d should paginate instead of truncating changed spreads", p)
		}
		wantFooter := fmt.Sprintf("Summary Page %d of %d", p, summaryPages)
		if !strings.Contains(body, wantFooter) {
			t.Errorf("summary page %d missing footer %q", p, wantFooter)
		}
		if p == 1 {
			if !strings.Contains(body, fmt.Sprintf("Page 1 of %d", summaryPages)) {
				t.Errorf("summary page 1 missing paginated index heading")
			}
		} else {
			wantCont := escapePDFText(fmt.Sprintf("Interactive Change Index (continued - Page %d of %d)", p, summaryPages))
			if !strings.Contains(body, wantCont) {
				t.Errorf("summary page %d missing continuation heading %q", p, wantCont)
			}
			if !strings.Contains(body, "Spread / Pages") {
				t.Errorf("summary page %d missing repeated table header", p)
			}
		}
		if p < summaryPages && !strings.Contains(body, "Continued on next page") {
			t.Errorf("summary page %d missing continuation hint", p)
		}
		if p == summaryPages && strings.Contains(body, "Continued on next page") {
			t.Errorf("final summary page %d should not display continuation hint", p)
		}

		annotsObj, ok := pDict.Find("Annots")
		if !ok {
			t.Fatalf("summary page %d missing /Annots", p)
		}
		annotsArr, err := pdfCtx.XRefTable.DereferenceArray(annotsObj)
		if err != nil {
			t.Fatalf("summary page %d deref /Annots failed: %v", p, err)
		}
		for idx, aObj := range annotsArr {
			ad, err := pdfCtx.XRefTable.DereferenceDict(aObj)
			if err != nil {
				t.Fatalf("summary page %d annot %d deref failed: %v", p, idx, err)
			}
			// Skip the external issues URI link on Page 1 when collecting spread /Dest targets.
			if p == 1 {
				if _, hasAction := ad.Find("A"); hasAction {
					continue
				}
			}
			destObj, ok := ad.Find("Dest")
			if !ok {
				t.Fatalf("summary page %d annot %d missing /Dest", p, idx)
			}
			destArr, err := pdfCtx.XRefTable.DereferenceArray(destObj)
			if err != nil || len(destArr) < 1 {
				t.Fatalf("summary page %d annot %d invalid /Dest: %v", p, idx, err)
			}
			ir, ok := destArr[0].(types.IndirectRef)
			if !ok {
				t.Fatalf("summary page %d annot %d /Dest[0] not IndirectRef: %T", p, idx, destArr[0])
			}
			gotDestObjNrs = append(gotDestObjNrs, ir.ObjectNumber.Value())
		}
	}

	if len(gotDestObjNrs) != totalSpreads {
		t.Fatalf("total clickable links across %d summary pages = %d, want %d", summaryPages, len(gotDestObjNrs), totalSpreads)
	}
	for i := 0; i < totalSpreads; i++ {
		if gotDestObjNrs[i] != wantSpreadObjNrs[i] {
			t.Fatalf("link %d target obj = %d, want spread %d obj %d", i+1, gotDestObjNrs[i], i+1, wantSpreadObjNrs[i])
		}
	}

	// Confirm --no-summary still omits all summary pages.
	noSumPath, _ := runPipeline(t, testpdf.DocumentSpec{Pages: oldPages}, testpdf.DocumentSpec{Pages: newPages}, palette.Default(), Options{NoSummary: true})
	noSumCtx, _, err := extract.OpenContext(context.Background(), noSumPath)
	if err != nil {
		t.Fatal(err)
	}
	if noSumCtx.PageCount != totalSpreads {
		t.Fatalf("--no-summary PageCount = %d, want %d", noSumCtx.PageCount, totalSpreads)
	}
}

func TestGeneratorMetadata(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "", want: "Generated by difolio (dev)"},
		{in: "dev", want: "Generated by difolio (dev)"},
		{in: "(devel)", want: "Generated by difolio (dev)"},
		{in: "0.1.0", want: "Generated by difolio v0.1.0"},
		{in: "v0.1.0", want: "Generated by difolio v0.1.0"},
		{in: "v0.2.0-rc1", want: "Generated by difolio v0.2.0-rc1"},
	}
	for _, tc := range cases {
		if got := GeneratorMetadata(tc.in); got != tc.want {
			t.Errorf("GeneratorMetadata(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRenderPDF_IssuesLinkAndDocumentInfoMetadata(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	// Include parentheses in filenames to verify PDF Info StringLiteral escaping.
	spec := testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Identical content."}}},
		},
	}
	oldPath, err := testpdf.WriteFile(dir, "spec (v1).pdf", spec)
	if err != nil {
		t.Fatal(err)
	}
	newPath, err := testpdf.WriteFile(dir, "spec (v2).pdf", spec)
	if err != nil {
		t.Fatal(err)
	}
	oldRaw, err := extract.ExtractDocument(ctx, oldPath, "old")
	if err != nil {
		t.Fatal(err)
	}
	newRaw, err := extract.ExtractDocument(ctx, newPath, "new")
	if err != nil {
		t.Fatal(err)
	}
	res, err := diff.Compare(layout.AnalyzeDocument(oldRaw, "old"), layout.AnalyzeDocument(newRaw, "new"), diff.Options{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}

	for _, noSummary := range []bool{false, true} {
		outPath := filepath.Join(dir, fmt.Sprintf("out-%v.pdf", noSummary))
		opts := Options{NoSummary: noSummary, Version: "v0.1.0"}
		if err := RenderPDF(ctx, res, oldPath, newPath, palette.Default(), opts, outPath); err != nil {
			t.Fatalf("RenderPDF(noSummary=%v) failed: %v", noSummary, err)
		}
		conf := pdfmodel.NewStatelessConfiguration()
		conf.ValidationMode = pdfmodel.ValidationRelaxed
		if err := api.ValidateFile(ctx, outPath, conf, nil); err != nil {
			t.Fatalf("ValidateFile(noSummary=%v) failed: %v", noSummary, err)
		}

		pdfCtx, _, err := extract.OpenContext(ctx, outPath)
		if err != nil {
			t.Fatal(err)
		}
		if pdfCtx.XRefTable.Info == nil {
			t.Fatalf("output PDF (noSummary=%v) missing /Info dictionary", noSummary)
		}
		infoDict, err := pdfCtx.XRefTable.DereferenceDict(*pdfCtx.XRefTable.Info)
		if err != nil || infoDict == nil {
			t.Fatalf("dereference /Info failed: %v", err)
		}
		wantGen := "Generated by difolio v0.1.0"
		for _, key := range []string{"Creator", "Producer"} {
			got := infoDict.StringEntry(key)
			if got == nil || *got != wantGen {
				t.Errorf("noSummary=%v /Info /%s = %v, want %q", noSummary, key, got, wantGen)
			}
		}
		if subj := infoDict.StringEntry("Subject"); subj == nil || !strings.Contains(*subj, "PDF comparison") {
			t.Errorf("noSummary=%v /Info /Subject = %v", noSummary, subj)
		}

		if !noSummary {
			// Even on identical documents (0 changed spreads), Page 1 must have the clickable issues URI link.
			p1Dict, _, _, err := pdfCtx.PageDict(ctx, 1, true)
			if err != nil {
				t.Fatal(err)
			}
			annotsObj, ok := p1Dict.Find("Annots")
			if !ok {
				t.Fatalf("identical-doc Summary Cover Page missing /Annots issues link")
			}
			annotsArr, err := pdfCtx.XRefTable.DereferenceArray(annotsObj)
			if err != nil || len(annotsArr) != 1 {
				t.Fatalf("identical-doc Summary Cover Page /Annots len = %d (err=%v), want 1", len(annotsArr), err)
			}
			ad, err := pdfCtx.XRefTable.DereferenceDict(annotsArr[0])
			if err != nil {
				t.Fatal(err)
			}
			aObj, ok := ad.Find("A")
			if !ok {
				t.Fatalf("issues link missing /A action dict")
			}
			aDict, err := pdfCtx.XRefTable.DereferenceDict(aObj)
			if err != nil {
				t.Fatal(err)
			}
			if uri := aDict.StringEntry("URI"); uri == nil || *uri != DefaultIssuesURL {
				t.Fatalf("issues link /URI = %v, want %q", uri, DefaultIssuesURL)
			}
		}
	}
}
