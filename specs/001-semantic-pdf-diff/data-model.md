# Phase 1 Data Model: Semantic Layout-Aware PDF Diff (`difolio`)

**Feature**: `001-semantic-pdf-diff` | **Date**: 2026-12-07

All coordinates inside `internal/extract`, `internal/layout`, and `internal/diff` use **canonical top-down page space** in PDF points (`1pt = 1/72 in`), where `(0, 0)` is the top-left corner of the rotated page's visible box (`/CropBox`, falling back to `/MediaBox`), `+X` points right, and `+Y` points downward. Only `internal/render` converts back to PDF bottom-up user space during spread rendering.

---

## 1. Geometry Primitives (`internal/model`)

### `Rect`
Represents an axis-aligned bounding box in canonical top-down page points.
- `X float64`: Left edge (`>= 0` after clipping to page bounds).
- `Y float64`: Top edge (`>= 0` after clipping to page bounds).
- `Width float64`: Box width (`>= 0`; guarded against `<= 0` in all area/IoU/scale math).
- `Height float64`: Box height (`>= 0`; guarded against `<= 0`).
- **Validation / Invariants:** `IsEmpty() bool` returns `Width <= 0 || Height <= 0`; `Union(other Rect)`, `Intersects(other Rect)`, `IoU(other Rect)`, and `Center() Point` handle empty rects safely with zero division-by-zero risk.

### `Point`
- `X float64`
- `Y float64`

### `PageTransform`
Affine mapping from a single source page's canonical top-down coordinates into a spread's canvas coordinates.
- `Scale float64`: Uniform aspect-preserving scale factor (`> 0`).
- `OffsetX float64`: Horizontal translation in spread space.
- `OffsetY float64`: Vertical translation in spread space.
- `PageHeight float64`: Original visible page height (used when flipping to PDF bottom-up coordinates).

---

## 2. Extracted Document Entities (`internal/model`, produced by `internal/extract` + `internal/layout`)

### `Document`
- `Path string`: Input file path as supplied on CLI.
- `FileName string`: Base filename (`filepath.Base(Path)`) displayed on the Summary Cover Page.
- `FileSize int64`: Byte size of the PDF file.
- `Pages []Page`: 0-indexed slice of extracted pages (`PageNumber = idx + 1`).

### `Page`
- `Number int`: 1-based page number in source document.
- `Width float64`: Visible page width in points after `/Rotate` normalization (`> 0`).
- `Height float64`: Visible page height in points after `/Rotate` normalization (`> 0`).
- `Rotation int`: Normalized page rotation (`0`, `90`, `180`, `270`).
- `CropBox Rect`: Raw PDF visible box before normalization (used by `internal/render` for Form XObject `/BBox`).
- `Blocks []TextBlock`: Ordered text blocks in column-aware reading order (produced by `internal/layout`).
- `Assets []VisualAsset`: Extracted embedded raster images and non-trivial vector drawing groups.
- **Invariant:** A blank page has `len(Blocks) == 0 && len(Assets) == 0` and valid positive `Width`, `Height`.

### `TextSpan` (raw extraction unit, input to `internal/layout`)
- `Text string`: Decoded Unicode text run.
- `BBox Rect`: Tight page-space bounding box.
- `FontName string`: Resolved PDF font name.
- `FontSize float64`: Effective rendered font size in points (`> 0`).
- `BaselineY float64`: Baseline Y coordinate for same-line grouping.

### `Word`
- `Text string`: Single non-whitespace token (original display text).
- `Normalized string`: Normalized token used for semantic comparison (trimmed, canonical Unicode/whitespace).
- `BBox Rect`: Exact word bounding box in page space.
- `LineIndex int`: Index within parent `TextLine`.

### `TextLine`
- `Words []Word`: Ordered words from left to right.
- `Text string`: Joined line text.
- `BBox Rect`: Union of word bounding boxes.
- `FontSize float64`: Dominant line font size.

### `TextBlock`
- `ID string`: Deterministic identifier (`"<side>:p<page>:b<idx>"`).
- `PageNumber int`: 1-based source page number.
- `ColumnIndex int`: Detected column index (`0` for single-column or full-width spanning band).
- `Lines []TextLine`: Ordered lines top-to-bottom.
- `Text string`: Joined normalized block text.
- `NormalizedHash string`: SHA-256 hex digest of whitespace-normalized `Text` for fast document-wide exact matching.
- `BBox Rect`: Union of line bounding boxes.

### `AssetKind` (enum)
- `AssetRasterImage`: Embedded raster image (`/Subtype /Image` XObject or inline image `BI..EI`).
- `AssetVectorGroup`: Clustered contiguous non-trivial vector paths (excluding single hairline rules and simple page-frame borders).

### `VisualAsset`
- `ID string`: Deterministic identifier (`"<side>:p<page>:a<idx>"`).
- `PageNumber int`: 1-based source page number.
- `Kind AssetKind`
- `BBox Rect`: CTM-transformed visible bounding box in page space.
- `PixelWidth int`, `PixelHeight int`: Intrinsic pixel dimensions for raster images (`0` for vector groups).
- `VisualDigest string`: SHA-256 digest of decoded canonical RGBA pixels (for raster images, ignoring lossless re-encoding; fallback to normalized stream+metadata digest if exotic filter) OR normalized relative geometry + color signature (for vector groups).

---

## 3. Diff & Alignment Entities (`internal/diff`)

### `SpreadKind` (enum)
- `SpreadPaired`: Both left (`old`) and right (`new`) pages present.
- `SpreadPageAdded`: Left side is a `"PAGE ADDED"` hatched placeholder; right side is an inserted `new` page.
- `SpreadPageDeleted`: Left side is a deleted `old` page; right side is a `"PAGE DELETED"` hatched placeholder.

### `ChangeKind` (enum)
- `ChangeAddition`
- `ChangeDeletion`
- `ChangeModification`
- `ChangeAssetAdded` (`IMG ADDED`)
- `ChangeAssetRemoved` (`IMG REMOVED`)
- `ChangeAssetChanged` (`IMG CHANGED`)
- `ChangeShift` (unchanged content shifted `> 4pt` or across pages; rendered only with `--show-shifts`)

### `DiffResult`
Top-level output of the comparison pipeline.
- `OldMeta DocumentMeta`: Filename, size, page count.
- `NewMeta DocumentMeta`: Filename, size, page count.
- `GeneratedAt time.Time`: Injectable timestamp for Summary Cover Page metadata.
- `Spreads []SpreadDiff`: Ordered sequence of aligned (and optionally `--pages`-filtered) spreads.
- `Scorecard Scorecard`: Aggregate totals across all included spreads.

### `Scorecard`
- `Additions int`: Total addition change blocks/entries.
- `Deletions int`: Total deletion change blocks/entries.
- `Modifications int`: Total modified line/block entries.
- `VisualAssetChanges int`: Total `IMG ADDED` + `IMG REMOVED` + `IMG CHANGED` entries.
- `TotalChanges() int`: Sum of the four categories above (`0` for identical documents).

### `SpreadDiff`
- `SpreadIndex int`: 1-based spread sequence number among aligned spreads.
- `Kind SpreadKind`
- `OldPage *Page`: Nil when `Kind == SpreadPageAdded`.
- `NewPage *Page`: Nil when `Kind == SpreadPageDeleted`.
- `Additions []RegionAnnotation`: Right-page boxes + right margin bars.
- `Deletions []DeletionAnnotation`: Left-page boxes + strikethroughs + left margin bars + right-page target hairline Y (`TargetY`).
- `Modifications []ModificationAnnotation`: Macro boxes on both sides + left micro-deletion word boxes + right micro-addition word boxes.
- `AssetChanges []AssetAnnotation`: Asset bounding box, side (`Left`/`Right`/`Both`), kind (`IMG CHANGED`/`IMG ADDED`/`IMG REMOVED`).
- `Shifts []ShiftAnnotation`: Unchanged blocks shifted `> 4pt` or across pages (drawn only when `--show-shifts` is true).
- `Connectors []GutterConnector`: Same-spread left-Y to right-Y connector splines (omitted when `--no-connectors` is true).
- `Summary PageChangeSummary`: Per-spread counts used by the Interactive Change Index on Page 1.

### `RegionAnnotation`
- `Boxes []Rect`: Line-level or word-level highlight rectangles.
- `MarginSpan YRange`: Vertical `[MinY, MaxY]` span for the `3pt` outer margin bar.

### `DeletionAnnotation`
- `LeftBoxes []Rect`: Deleted text bounding boxes on the left page (each receives Deletion Fill + midpoint `1pt` strikethrough).
- `LeftMarginSpan YRange`: Outer left margin vertical bar span.
- `RightTargetY float64`: Interpolated vertical position on the right page for the `1pt` horizontal hairline + inward-pointing caret (`▸`).
- `HasRightTarget bool`: True whenever `Kind == SpreadPaired` (false on `"PAGE DELETED"` orphan spreads).

### `ModificationAnnotation`
- `LeftMacroBoxes []Rect`: Full modified line/block boxes on left page.
- `RightMacroBoxes []Rect`: Full modified line/block boxes on right page.
- `LeftMarginSpan YRange`, `RightMarginSpan YRange`: Outer margin bar spans on both sides.
- `LeftMicroDeletions []Rect`: Specific removed/replaced words on left page (Deletion Fill + strikethrough).
- `RightMicroAdditions []Rect`: Specific replacement words on right page (Addition Fill + `1pt` bottom underline).

### `AssetAnnotation`
- `Side Side` (`SideLeft`, `SideRight`, `SideBoth`)
- `LeftBBox *Rect`, `RightBBox *Rect`
- `Badge string`: Exact label `"IMG CHANGED"`, `"IMG ADDED"`, or `"IMG REMOVED"`.

### `GutterConnector`
- `LeftX float64`: Horizontal anchor at the right edge of the left-page text/asset block (ignoring empty inner page margin).
- `LeftY float64`: Vertical anchor on the left-page block.
- `RightX float64`: Horizontal anchor at the left edge of the right-page text/asset block (ignoring empty inner page margin).
- `RightY float64`: Vertical anchor on the right-page block.
- `Kind ChangeKind`: Links same-spread modified, added, or deleted correspondences only.

---

## 4. Presentation & Configuration Entities (`internal/palette`, `internal/cli`)

### `Config` (validated CLI configuration)
- `OldPath string` (required)
- `NewPath string` (required)
- `OutputPath string` (default `"diff.pdf"`)
- `PaletteName string` (`"default"` | `"colorblind"`, default `"default"`)
- `NoSummary bool`
- `ShowConnectors bool` (default `false`)
- `ShowShifts bool`
- `PageRange *PageSet` (optional parsed 1-based inclusive set from `--pages`)
- `GutterWidth float64` (default `30.0`, constrained to `[24.0, 36.0]`)
- `ShiftThreshold float64` (default `4.0`)

### `Color` & `Palette` (`internal/palette`)
- `Color`: `{R, G, B float64}` normalized to `[0, 1]` + `Alpha float64` (`[0, 1]`).
- `Palette`:
  - `Name string` (`"default"` or `"colorblind"`)
  - `AdditionFill`, `AdditionStroke Color`
  - `DeletionFill`, `DeletionStroke Color`
  - `ModificationFill`, `ModificationStroke Color`
  - `AssetStroke Color`
  - `ConnectorStroke Color`
  - `ShiftStroke Color` (`#8C959F`, `0.30`)
  - `DividerStroke Color` (`#D0D7DE`, `1.0`)
  - Non-color cue flags:
    - `AdditionUnderline bool`, `AdditionMarginGlyph string` (`"+"` for colorblind, `""` for default)
    - `DeletionMarginGlyph string` (`"-"` for colorblind, `""` for default)
    - `ModificationMarginDash float64` (`3.0` for colorblind, `0` solid for default)
    - `AssetDashPattern []float64` (`[2, 2]` dotted for colorblind, `[4, 3]` dashed for default)

---

## 5. Processing Pipeline State Flow

```text
CLI Args
  └─► Config (validate args → exit 2 on error; verify inputs & output≠input → exit 1 on error)
        └─► extract.ExtractDocument(ctx, oldPath) / ExtractDocument(ctx, newPath)
              └─► layout.AnalyzeDocument(rawDoc)           [column-aware reading order + blocks]
                    └─► diff.Compare(oldDoc, newDoc, opts) [DP page align → doc-wide text diff → asset diff → page filter]
                          └─► render.WritePDF(ctx, diffResult, oldPath, newPath, palette, outPath)
                                [Form XObject spreads + overlays + Cover Page links → atomic temp-file rename]
```
