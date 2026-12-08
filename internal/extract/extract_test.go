package extract

import (
	"compress/zlib"
	"context"
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alberto-cerato/difolio/internal/model"
	"github.com/alberto-cerato/difolio/internal/testpdf"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func TestOpenContext_ErrorClassification(t *testing.T) {
	dir := t.TempDir()

	corruptPath := filepath.Join(dir, "corrupt.pdf")
	if err := os.WriteFile(corruptPath, []byte("not a valid pdf file"), 0o600); err != nil {
		t.Fatal(err)
	}

	encPath, err := testpdf.WriteFile(dir, "encrypted.pdf", testpdf.DocumentSpec{
		Pages:     []testpdf.PageSpec{{Width: 612, Height: 792}},
		Encrypted: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{name: "missing file", path: filepath.Join(dir, "does-not-exist.pdf"), wantErr: ErrFileNotFound},
		{name: "corrupt file", path: corruptPath, wantErr: ErrCorruptPDF},
		{name: "encrypted pdf", path: encPath, wantErr: ErrEncryptedPDF},
		{name: "directory path", path: dir, wantErr: ErrCorruptPDF},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := OpenContext(context.Background(), tc.path)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("OpenContext(%s) err = %v, want errors.Is(_, %v)", tc.path, err, tc.wantErr)
			}
		})
	}
}

func TestExtractDocument_TextRotationAndFormXObject(t *testing.T) {
	dir := t.TempDir()
	pdfPath, err := testpdf.WriteFile(dir, "sample.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Texts: []testpdf.TextItem{
					{X: 72, Y: 100, FontSize: 12, Text: "Hello semantic diff"},
				},
				FormOps: "BT /F1 12 Tf 1 0 0 1 72 600 Tm (Inside Form XObject) Tj ET",
			},
			{
				Width:  612,
				Height: 792,
				Rotate: 90,
				Texts: []testpdf.TextItem{
					{X: 72, Y: 100, FontSize: 12, Text: "Rotated page"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	doc, err := ExtractDocument(context.Background(), pdfPath, "old")
	if err != nil {
		t.Fatalf("ExtractDocument failed: %v", err)
	}
	if len(doc.Pages) != 2 {
		t.Fatalf("page count = %d, want 2", len(doc.Pages))
	}

	var p1Texts []string
	for _, sp := range doc.Pages[0].Spans {
		p1Texts = append(p1Texts, sp.Text)
	}
	joined := strings.Join(p1Texts, " | ")
	if !strings.Contains(joined, "Hello semantic diff") || !strings.Contains(joined, "Inside Form XObject") {
		t.Fatalf("page 1 spans missing expected text: %q", joined)
	}

	// Page 2 rotated 90 degrees swaps visible width and height.
	if doc.Pages[1].Width != 792 || doc.Pages[1].Height != 612 || doc.Pages[1].Rotation != 90 {
		t.Fatalf("rotated page dims = (%v, %v, rot=%d), want (792, 612, rot=90)",
			doc.Pages[1].Width, doc.Pages[1].Height, doc.Pages[1].Rotation)
	}
}

func TestParseToUnicodeCMap(t *testing.T) {
	cmap := []byte(`
/CIDInit /ProcSet findresource begin
2 beginbfchar
<0001> <0041>
<0002> <0042>
endbfchar
1 beginbfrange
<0010> <0012> <0061>
endbfrange
end
`)
	fi := loadFont(nil, nil)
	parseToUnicodeCMap(cmap, fi)

	got, _ := fi.decodeBytes([]byte{0x00, 0x01, 0x00, 0x02, 0x00, 0x10, 0x00, 0x11, 0x00, 0x12})
	if got != "ABabc" {
		t.Fatalf("decoded CMap = %q, want %q", got, "ABabc")
	}
}

func TestParseToUnicodeCMap_DictionaryDelimitersDoNotHang(t *testing.T) {
	// Real-world ToUnicode CMaps produced by LuaLaTeX, Chrome/Skia, and LibreOffice
	// contain PostScript dictionary delimiters << ... >> inside /CIDSystemInfo.
	cmap := []byte(`
/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def
/CMapName /Adobe-Identity-UCS def
/CMapType 2 def
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
2 beginbfchar
<0048> <0048>
<0069> <0069>
endbfchar
1 beginbfrange
<0021> <0021> [<0021>]
endbfrange
endcmap
CMapName currentdict /CMap defineresource pop
end
end
`)
	fi := loadFont(nil, nil)
	parseToUnicodeCMap(cmap, fi)

	got, _ := fi.decodeBytes([]byte{0x00, 0x48, 0x00, 0x69, 0x00, 0x21})
	if got != "Hi!" {
		t.Fatalf("decoded = %q, want %q", got, "Hi!")
	}
}

func TestLoadFont_Type3FontMatrixScalesWidths(t *testing.T) {
	// pdflatex Type 3 PK fonts define /FontMatrix (e.g. [0.012 0 0 0.012 0 0])
	// whose /Widths entries are in glyph space, not 1/1000 of em.
	conf := pdfmodel.NewStatelessConfiguration()
	ctx, err := pdfcpu.CreateContextWithXRefTable(conf, &types.Dim{Width: 612, Height: 792})
	if err != nil {
		t.Fatal(err)
	}
	fontDict := types.Dict{
		"Type":       types.Name("Font"),
		"Subtype":    types.Name("Type3"),
		"Name":       types.Name("F37"),
		"FontMatrix": types.Array{types.Float(0.012), types.Integer(0), types.Integer(0), types.Float(0.012), types.Integer(0), types.Integer(0)},
		"FirstChar":  types.Integer(65),
		"LastChar":   types.Integer(66),
		"Widths":     types.Array{types.Integer(50), types.Integer(45)},
	}
	fi := loadFont(ctx.XRefTable, fontDict)
	gotText, gotWidth := fi.decodeBytes([]byte("AB"))
	if gotText != "AB" {
		t.Fatalf("decoded text = %q, want %q", gotText, "AB")
	}
	// Expected width in thousandths of em: (50 + 45) * 0.012 * 1000 = 1140.0
	wantWidth := 1140.0
	if gotWidth < wantWidth-1 || gotWidth > wantWidth+1 {
		t.Fatalf("Type 3 scaled width = %.2f, want %.2f (unscaled glyph width would be 95)", gotWidth, wantWidth)
	}
}

func TestStreamDocument_OrderAndEarlyStop(t *testing.T) {
	dir := t.TempDir()
	pdfPath, err := testpdf.WriteFile(dir, "multi.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Page one"}}},
			{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Page two"}}},
			{Width: 612, Height: 792, Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: "Page three"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var visited []int
	meta, err := StreamDocument(context.Background(), pdfPath, "old", func(p model.Page) error {
		visited = append(visited, p.Number)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamDocument failed: %v", err)
	}
	if meta.PageCount != 3 || meta.FileName != "multi.pdf" || meta.FileSize <= 0 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if len(visited) != 3 || visited[0] != 1 || visited[1] != 2 || visited[2] != 3 {
		t.Fatalf("visited pages = %v, want [1 2 3]", visited)
	}

	sentinel := errors.New("stop after page 1")
	stoppedCount := 0
	_, err = StreamDocument(context.Background(), pdfPath, "old", func(p model.Page) error {
		stoppedCount++
		return sentinel
	})
	if !errors.Is(err, sentinel) || stoppedCount != 1 {
		t.Fatalf("early stop got err=%v count=%d, want sentinel and count=1", err, stoppedCount)
	}
}

func TestExtractAssets_LosslessRecompressionVsVisualChangeAndDecorations(t *testing.T) {
	dir := t.TempDir()

	// Identical pixels compressed with BestSpeed vs BestCompression should match visual digest.
	imgBase := testpdf.ImageItem{
		X: 100, Y: 100, Width: 120, Height: 80, PixelW: 16, PixelH: 16,
		Color: color.RGBA{R: 40, G: 120, B: 200, A: 255}, FlateLevel: zlib.BestSpeed,
	}
	imgRecompressed := imgBase
	imgRecompressed.FlateLevel = zlib.BestCompression

	imgChanged := imgBase
	imgChanged.Pattern = true // visually different, identical dimensions

	// Include a hairline horizontal rule, an outer page border, and a non-trivial chart cluster.
	decorAndChart := []testpdf.PathItem{
		{RawOps: "0.5 w 50 700 m 560 700 l S"},                      // hairline divider (filtered)
		{RawOps: "1 w 10 10 592 772 re S"},                          // outer page frame (filtered)
		{RawOps: "0 0 1 rg 100 300 40 80 re f 145 300 40 120 re f"}, // 2-bar chart (kept & clustered)
	}

	p1, err := testpdf.WriteFile(dir, "a.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{{Width: 612, Height: 792, Images: []testpdf.ImageItem{imgBase}, Paths: decorAndChart}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := testpdf.WriteFile(dir, "b.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{{Width: 612, Height: 792, Images: []testpdf.ImageItem{imgRecompressed}, Paths: decorAndChart}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p3, err := testpdf.WriteFile(dir, "c.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{{Width: 612, Height: 792, Images: []testpdf.ImageItem{imgChanged}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	docA, err := ExtractDocument(context.Background(), p1, "old")
	if err != nil {
		t.Fatal(err)
	}
	docB, err := ExtractDocument(context.Background(), p2, "new")
	if err != nil {
		t.Fatal(err)
	}
	docC, err := ExtractDocument(context.Background(), p3, "new")
	if err != nil {
		t.Fatal(err)
	}

	findKind := func(assets []model.VisualAsset, kind model.AssetKind) []model.VisualAsset {
		var out []model.VisualAsset
		for _, a := range assets {
			if a.Kind == kind {
				out = append(out, a)
			}
		}
		return out
	}

	imgsA := findKind(docA.Pages[0].Assets, model.AssetRasterImage)
	imgsB := findKind(docB.Pages[0].Assets, model.AssetRasterImage)
	imgsC := findKind(docC.Pages[0].Assets, model.AssetRasterImage)
	if len(imgsA) != 1 || len(imgsB) != 1 || len(imgsC) != 1 {
		t.Fatalf("expected 1 raster image per doc, got %d, %d, %d", len(imgsA), len(imgsB), len(imgsC))
	}
	if imgsA[0].VisualDigest != imgsB[0].VisualDigest {
		t.Fatalf("lossless recompressed image changed digest: %s vs %s", imgsA[0].VisualDigest, imgsB[0].VisualDigest)
	}
	if imgsA[0].VisualDigest == imgsC[0].VisualDigest {
		t.Fatalf("visually different image produced identical digest")
	}

	vecsA := findKind(docA.Pages[0].Assets, model.AssetVectorGroup)
	if len(vecsA) != 1 {
		t.Fatalf("expected 1 clustered vector chart (hairline + page frame filtered), got %d: %+v", len(vecsA), vecsA)
	}
}

func TestExtractAssets_TableCellFillsWithEmbeddedImageAndNestedFrames(t *testing.T) {
	dir := t.TempDir()

	// Table with adjacent unstroked cell background fills, text inside cells, and a raster image inside cell 1.
	tableCellFills := []testpdf.PathItem{
		{RawOps: "1 g 100 500 m 170 500 l 170 670 l 100 670 l f"},
		{RawOps: "0.96 g 170 500 m 270 500 l 270 585 l 170 585 l f"},
		{RawOps: "0.96 g 170 585 m 270 585 l 270 670 l 170 670 l f"},
		{RawOps: "1 g 270 500 m 500 500 l 500 585 l 270 585 l f"},
		{RawOps: "1 g 270 585 m 500 585 l 500 670 l 270 670 l f"},
	}
	// Plus a genuine stroked outer frame with a disconnected inner stroked diagram (> 8pt inset):
	// both must merge into ONE single VectorGroup rather than producing a box inside a box.
	nestedDiagram := []testpdf.PathItem{
		{RawOps: "0.8 w 100 100 200 120 re S"},
		{RawOps: "0.8 w 140 130 50 40 re S 200 130 50 40 re S"},
	}

	pdfPath, err := testpdf.WriteFile(dir, "table_and_nested.pdf", testpdf.DocumentSpec{
		Pages: []testpdf.PageSpec{
			{
				Width:  612,
				Height: 792,
				Paths:  append(tableCellFills, nestedDiagram...),
				Texts: []testpdf.TextItem{
					{X: 180, Y: 250, FontSize: 10, Text: "Utilizzatore"},
					{X: 280, Y: 250, FontSize: 10, Text: "Ex Dipendente"},
				},
				Images: []testpdf.ImageItem{
					{X: 115, Y: 180, Width: 30, Height: 60, PixelW: 12, PixelH: 12, Color: color.RGBA{R: 180, G: 60, B: 60, A: 255}},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	doc, err := ExtractDocument(context.Background(), pdfPath, "old")
	if err != nil {
		t.Fatal(err)
	}

	var rasters, vectors int
	for _, a := range doc.Pages[0].Assets {
		switch a.Kind {
		case model.AssetRasterImage:
			rasters++
		case model.AssetVectorGroup:
			vectors++
		}
	}
	if rasters != 1 {
		t.Fatalf("expected 1 raster image, got %d", rasters)
	}
	if vectors != 1 {
		t.Fatalf("expected 1 unified vector diagram (table fills excluded, nested diagram merged), got %d: %+v", vectors, doc.Pages[0].Assets)
	}
}
