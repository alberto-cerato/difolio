package model

// Document represents an extracted input PDF document.
type Document struct {
	Path     string
	FileName string
	FileSize int64
	Pages    []Page
}

// DocumentMeta carries lightweight summary metadata about an input PDF.
type DocumentMeta struct {
	Path      string
	FileName  string
	FileSize  int64
	PageCount int
}

// Meta returns lightweight DocumentMeta derived from the Document.
func (d Document) Meta() DocumentMeta {
	return DocumentMeta{
		Path:      d.Path,
		FileName:  d.FileName,
		FileSize:  d.FileSize,
		PageCount: len(d.Pages),
	}
}

// Page represents a single extracted PDF page normalized to canonical top-down space.
type Page struct {
	Number   int
	Width    float64
	Height   float64
	Rotation int
	CropBox  Rect
	Spans    []TextSpan
	Blocks   []TextBlock
	Assets   []VisualAsset
}

// TextSpan represents a raw positioned Unicode text run extracted from a page content stream.
type TextSpan struct {
	Text      string
	BBox      Rect
	FontName  string
	FontSize  float64
	BaselineY float64
}

// Word represents a single non-whitespace token within a TextLine.
type Word struct {
	Text       string
	Normalized string
	BBox       Rect
	LineIndex  int
}

// TextLine represents a horizontal sequence of words sharing a baseline.
type TextLine struct {
	Words    []Word
	Text     string
	BBox     Rect
	FontSize float64
}

// TextBlock represents a semantic paragraph or text block in column-aware reading order.
type TextBlock struct {
	ID             string
	PageNumber     int
	ColumnIndex    int
	Lines          []TextLine
	Text           string
	NormalizedHash string
	BBox           Rect
}

// Words returns all words across all lines in the block in reading order.
func (b TextBlock) Words() []Word {
	total := 0
	for _, ln := range b.Lines {
		total += len(ln.Words)
	}
	words := make([]Word, 0, total)
	for _, ln := range b.Lines {
		words = append(words, ln.Words...)
	}
	return words
}

// AssetKind distinguishes embedded raster images from clustered vector drawing groups.
type AssetKind int

const (
	// AssetRasterImage denotes an embedded PDF Image XObject or inline image.
	AssetRasterImage AssetKind = iota
	// AssetVectorGroup denotes a contiguous cluster of non-trivial vector drawing paths.
	AssetVectorGroup
)

// String returns a human-readable name for the AssetKind.
func (k AssetKind) String() string {
	switch k {
	case AssetRasterImage:
		return "raster_image"
	case AssetVectorGroup:
		return "vector_group"
	default:
		return "unknown"
	}
}

// VisualAsset represents a non-text graphical element extracted from a PDF page.
type VisualAsset struct {
	ID           string
	PageNumber   int
	Kind         AssetKind
	BBox         Rect
	PixelWidth   int
	PixelHeight  int
	VisualDigest string
}
