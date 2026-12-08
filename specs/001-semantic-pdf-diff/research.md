# Phase 0 Research: Semantic Layout-Aware PDF Diff (`difolio`)

**Feature**: `001-semantic-pdf-diff` | **Date**: 2026-12-07

This document resolves all technical unknowns for implementing `difolio` as a single, portable, pure-Go (`CGO_ENABLED=0`) CLI binary conforming to [spec.md](spec.md) and [constitution.md](../../.specify/memory/constitution.md).

---

## 1. Pure-Go PDF Container, Extraction, and Composition Engine

### Decision
Use **`github.com/pdfcpu/pdfcpu`** (Apache 2.0, pure Go, `CGO_ENABLED=0`) as the single PDF container parser, validator, and writer, paired with focused internal Go packages:
- `internal/extract`: Pure-Go PDF content-stream interpreter over `pdfcpu`'s parsed page dictionaries, resolved `/Resources`, and decoded streams to extract positioned text tokens, decoded embedded raster images, and clustered vector drawing groups.
- `internal/render`: Native PDF spread composer built on `pdfcpu`'s XRef/object model (`pkg/pdfcpu/model`, `pkg/pdfcpu/types`), importing original source pages as self-contained **Form XObjects** and painting vector overlays, ExtGState transparency/multiply highlights, gutter connectors, hatched placeholders, and the interactive Summary Cover Page with `/Subtype /Link` internal annotations.

### Rationale
- **Constitutional compliance:** 100% pure Go with `CGO_ENABLED=0` across Linux, macOS, and Windows (`amd64` and `arm64`), zero runtime dependencies, Apache 2.0 permissive license, lean single binary (~15–20 MB), and instant CLI startup (<15 ms).
- **Vector preservation:** Wrapping each source page as a Form XObject (`/Type /XObject /Subtype /Form`) preserves 100% crisp native text, fonts, colors, and vector graphics on both halves of every spread without lossy rasterization.
- **Full low-level control:** `pdfcpu` handles ISO-32000 container complexities (XRef streams, object streams, incremental updates, encryption detection, stream filters, validation), while our own `extract` and `render` packages give exact control over bounding boxes, `/BM /Multiply` ExtGState dicts, dashed/dotted strokes, cubic Bézier splines, and internal link destinations.
- **Deterministic testability:** Synthetic PDF fixtures (multi-column, Portrait/Landscape, image-embedded, blank, corrupt) can be generated directly in pure-Go tests using `t.TempDir()` with zero external tools.

### Alternatives Considered
| Alternative | Why Rejected |
|---|---|
| `github.com/klippa-app/go-pdfium` (wazero WASM) | Bundles a large (~25–40 MB) C++ WASM binary with per-run WASM initialization overhead and still requires a second PDF writer (`pdfcpu`) to compose vector Form XObject spreads, ExtGState Multiply overlays, and clickable internal Link annotations. |
| `seehuhn.de/go/pdf` | Licensed under **GPL-3.0** (copyleft), restricting permissive distribution. |
| `github.com/unidoc/unipdf` | Proprietary/commercial license; incompatible with open permissive single-binary distribution. |
| `github.com/ledongthuc/pdf` | Read-only, lacks full modern PDF object-stream coverage and PDF writing/composition capabilities. |
| `github.com/razvandimescu/gopdf` | Very early maturity (17 stars) compared to `pdfcpu` (~8.9k stars); higher stability risk for diverse real-world PDFs. |
| External binaries (`pdftoppm`, `mutool`, `gs`) | Explicitly prohibited by Constitution Principle I (zero external runtime dependencies). |

---

## 2. CLI Flag Parsing

### Decision
Use **`github.com/spf13/pflag`** (BSD-3-Clause, pure Go, zero transitive dependencies) inside `cmd/difolio` / `internal/cli` to parse POSIX/GNU-style flags (`-o`/`--output`, `--palette`, `--no-summary`, `--no-connectors`, `--show-shifts`, `--pages`, `-h`/`--help`).

### Rationale
- The project specification defines commands with flags appearing **after** positional arguments (`difolio old.pdf new.pdf -o diff.pdf --palette colorblind`) and short/long aliases (`-o`, `--output`).
- Go's standard library `flag.FlagSet` stops scanning flags at the first non-flag argument (`old.pdf`), which would break the documented CLI ergonomics without custom pre-sorting hacks.
- `spf13/pflag` has zero transitive dependencies, is pure Go, provides exact POSIX/GNU ergonomics, and makes distinguishing exit code `2` (flag/argument errors) from exit code `1` (runtime/I/O errors) clean and reliable.

### Alternatives Considered
| Alternative | Why Rejected |
|---|---|
| Standard library `flag` | Does not support flags after positional arguments or native `-o`/`--output` alias formatting without custom re-parsing glue. |
| `github.com/spf13/cobra` | Heavy for a single-command tool with no subcommands; violates simplicity/minimal-dependency principles. |

---

## 3. Content-Stream Text & Geometry Extraction (`internal/extract` + `internal/layout`)

### Decision
Implement a deterministic PDF graphics- and text-state interpreter in `internal/extract` paired with a column-aware layout analyzer in `internal/layout`:
1. **Graphics & Text State Machine (`internal/extract`):**
   - Tracks `q`/`Q`, `cm`, `BT`/`ET`, `Tm`, `Td`, `TD`, `T*`, `Tf`, `Tc`, `Tw`, `Tz`, `TL`, `Ts`, `Tj`, `TJ`, `'`, `"`, and recursive `Do` into Form XObjects.
   - Decodes glyph codes to Unicode via `/ToUnicode` CMap (`beginbfchar`/`beginbfrange`), `/Encoding` (`/Differences`, WinAnsi, MacRoman, PDFDocEncoding), and Identity-H fallback.
   - Computes exact glyph/run advance widths from font `/Widths` / `/W` CID width tables (with Standard-14 fallback metrics) and transforms coordinates into normalized top-down page space `(x, y, width, height)` accounting for `/CropBox` (falling back to `/MediaBox`) and `/Rotate` (`0`, `90`, `180`, `270`).
2. **Column-Aware Reading Order (`internal/layout`):**
   - Merges adjacent glyph runs into word tokens (splitting on whitespace or horizontal kerning gaps `> 0.25 * fontSize`) and clusters same-baseline words into lines.
   - Applies top-down XY-Cut partitioning: separates full-width spanning bands (titles, headers, footers) from multi-column bands detected via vertical whitespace gutter projection (`gutterWidth >= 1.5 * medianFontSize`, spanning a significant vertical portion of the band).
   - Orders columns left-to-right and lines top-to-bottom within each column, grouping lines into semantic `TextBlock`s (paragraphs) using vertical spacing (`> 1.45 * medianLineHeight`), indentation shifts, or font-size transitions.

### Rationale
- Directly satisfies `FR-005` (multi-column reading order without reading across column gaps), `FR-006` (accurate block/line/word bounding boxes for semantic diffing), and Edge Cases (empty pages, rotated pages, running headers/footers).
- Guards all geometry math against zero-width/zero-height boxes and empty pages (`0` text runs never divide by zero).

### Alternatives Considered
| Alternative | Why Rejected |
|---|---|
| Naive top-to-bottom / left-to-right sorting | Breaks two-column academic papers by interleaving left and right columns on the same horizontal line. |
| Rasterize + OCR | Explicitly forbidden non-goal (`FR-021`). |

---

## 4. Content-Aware Page Alignment (`internal/diff`)

### Decision
Align `old.Pages` and `new.Pages` using **weighted Needleman-Wunsch dynamic programming** with an edit-friendly pairing threshold:
- Per-page similarity `sim(i, j) ∈ [0.0, 1.0]` combines normalized word-multiset Dice/Jaccard similarity and visual-asset fingerprint overlap (ensuring raster-only pages also align accurately).
- Gap penalty `g = -0.15` for unmatched pages (`"PAGE ADDED"` / `"PAGE DELETED"`).
- Deterministic tie-breaking prefers diagonal pairing over gaps when scores are equal.

### Rationale
- Satisfies Clarification Q1 (`FR-003`):
  - **Mid-document insertion** (`[A, B]` vs. `[A, X, B]`): pairing `(A,A), (gap,X), (B,B)` scores `1.85` vs. misaligning `0.85` → cleanly isolates `X` with `"PAGE ADDED"`.
  - **Heavy page edit** (`[A, B, C]` vs. `[A, B', C]` even with `sim(B, B') = 0.05`): pairing `(B, B')` scores `+0.05` vs. delete+add `-0.30` → keeps legitimately edited pages paired side-by-side.
  - **Simultaneous delete + insert** (`[A, B, C]` vs. `[A, C, D]`): `(A,A), (B,gap), (C,C), (gap,D)` scores `1.70` vs. `1.00` → accurately isolates both `B` deleted and `D` added.
- Complexity is `O(M * N)` over page counts (`200 * 200 = 40,000` cells), executing in `< 1 ms` for 200-page documents (`SC-009`).

### Alternatives Considered
| Alternative | Why Rejected |
|---|---|
| Strict index pairing (`i == j`) | Misaligns all subsequent pages whenever a single page is inserted or deleted mid-document. |
| Exact hash page LCS | Fails to pair pages with even minor edits, falsely splitting modified pages into delete + add spreads. |

---

## 5. Document-Wide Semantic Text Diff & Two-Tier Macro/Micro Hierarchy (`internal/diff`)

### Decision
Implement a **two-stage document-wide semantic diff**:
1. **Document-wide block matching:** Flatten all ordered `TextBlock`s across both documents, normalize whitespace for content matching, and run Myers/Patience-style LCS across normalized block hashes to anchor all unchanged blocks document-wide (`FR-006`).
   - Matched identical blocks are suppressed from content highlights.
   - If a matched block moved `> 4pt` on the same page or reflowed to a different page, emit a `ShiftChange` (rendered only when `--show-shifts` is set, per `FR-007`).
2. **Unmatched hunk pairing & two-tier word diff:**
   - Within each gap between matched anchors, pair remaining `old` and `new` blocks whose normalized word-level Dice/LCS similarity is `>= 0.35` (preferring same-spread pairs on ties) as **Modified** blocks.
   - Unpaired `old` blocks become **Deletions** (calculating a right-page target hairline Y coordinate by interpolating between surrounding matched/modified blocks on that spread, per `FR-010`).
   - Unpaired `new` blocks become **Additions** (`FR-009`).
   - For each **Modified** block pair, run word/token-level Myers diff to emit:
     - **Macro level:** affected line/block bounding boxes on both pages (`Modification Macro Fill` + `3pt` outer margin bars).
     - **Micro level:** removed/replaced word boxes on left (`Deletion Fill` + `1pt` strikethrough) and replacement word boxes on right (`Addition Fill` + `1pt` bottom underline) (`FR-011`).
3. **Gutter connectors (`FR-013`):** Generated only when both source and target endpoints belong to the same aligned spread (cross-page reflowed blocks do not emit cross-spread connectors).

### Rationale
- Directly satisfies Clarification Q2 (`FR-006`, `FR-007`, `FR-013`) and `SC-003`/`SC-004` (100% reflow suppression across both intra-page and cross-page shifts, exact macro/micro two-tier highlights, and localized handling of changing running headers/footers).

### Alternatives Considered
| Alternative | Why Rejected |
|---|---|
| Per-page-only text diff | Triggers false delete/add highlights on every downstream page when an edit pushes text across a page break. |
| Pure character-level diff | Noisy mid-word highlights; fails the word/token precision requirement (`FR-011`, `SC-004`). |

---

## 6. Visual-Aware Raster Image & Vector Drawing Group Diffing (`internal/extract` + `internal/diff`)

### Decision
- **Embedded Raster Images:**
  - Extract every Image XObject (`Do`) and inline image (`BI..ID..EI`) with its CTM-transformed page bounding box and intrinsic pixel dimensions.
  - Decode standard PDF image streams in pure Go (`DCTDecode` via `image/jpeg`, `FlateDecode`/`LZWDecode`/raw uncompressed DeviceGray, DeviceRGB, DeviceCMYK, Indexed streams) into a canonical normalized RGBA buffer and compute a SHA-256 visual digest of the decoded pixels (plus fallback normalized stream+dimension digest for exotic filters like JBIG2/JPX).
  - Comparing decoded visual digests ignores lossless recompression (e.g., Flate re-leveling or metadata churn) while detecting any genuine visual replacement even when dimensions are identical (`FR-012`, `SC-006`).
- **Non-Trivial Vector Drawing Groups:**
  - Capture painted vector paths (`S`, `s`, `f`, `F`, `f*`, `B`, `B*`, `b`, `b*`) transformed by the current CTM.
  - Filter out trivial decorative elements: single straight axis-aligned hairline segments (`min(w, h) < 2pt`) and single outer page-frame border rectangles (`w > 0.90*pageW && h > 0.90*pageH`).
  - Cluster spatially overlapping or nearby paths (proximity threshold `8pt`) via Union-Find into contiguous `VectorGroup` assets, fingerprinting normalized relative path geometry, stroke/fill color, and element count.
- **Asset Matching:** Per aligned spread, match visual assets by spatial overlap (IoU / proximity) and visual digest to classify unchanged, `IMG CHANGED`, `IMG ADDED`, or `IMG REMOVED`.

### Rationale
- Directly satisfies Clarification Q3 (`FR-012`) and `SC-006` in 100% pure Go with zero external image libraries or C bindings.

### Alternatives Considered
| Alternative | Why Rejected |
|---|---|
| Raw compressed stream hash only | Produces false `IMG CHANGED` alerts when PDFs are re-exported with different Flate compression levels. |
| Full-page rasterization + pixel diff | Requires a C++ PDF rasterizer (violates pure-Go constraint) and flags text reflow noise. |

---

## 7. Atomic Output Handling, Mixed Page Scaling & Determinism (`internal/render`)

### Decision
- **Mixed Dimensions / Orientations (`FR-004`):** Each spread defines two half-slots: `leftSlot = (leftW, maxH)` and `rightSlot = (rightW, maxH)`, where `canvasW = leftW + gutterW + rightW` (`gutterW = 30pt` default) and `canvasH = max(leftH, rightH)`. Pages shorter than `canvasH` are vertically centered (or top-aligned consistently—using vertical centering inside the slot cleanly balances Portrait vs. Landscape spreads without aspect-ratio distortion), with an explicit affine `PageTransform{Scale, OffsetX, OffsetY}` shared between Form XObject placement and overlay coordinate projection.
- **Summary Cover Page (`FR-014`):** Uses Standard-14 Helvetica / Helvetica-Bold fonts (universal across PDF readers, zero external font files required), landscape dimensions matching the first spread (or US Letter landscape `792x612pt` if empty), and native PDF `/Subtype /Link` annotations referencing each changed spread's exact indirect page object reference (`/Dest [pageRef /Fit]`).
- **Atomic File Write & Input Protection (`FR-019`):** Before writing, resolve canonical paths (`filepath.Abs` + `filepath.EvalSymlinks` where existing) and check `os.SameFile` against both `old.pdf` and `new.pdf`; if matched, fail immediately with exit code `1`. Write to a temp file in `filepath.Dir(outPath)`, `Sync()`, check `Close()`, and atomically `os.Rename` into place (removing the temp file on any error).
- **Determinism (`FR-020`):** Sort all map keys before serializing PDF dictionaries, resources, and drawing operators; inject clock/timestamp via a small interface/option so unit tests can verify byte-for-byte deterministic output.

### Rationale
- Directly satisfies Clarification Q5 (`FR-019`), `FR-004`, `FR-014`, `FR-020`, and Constitution Principles I, II, IV, and V.

### Alternatives Considered
| Alternative | Why Rejected |
|---|---|
| Direct `os.Create(outPath)` truncation | Corrupts or wipes an existing output file if an error occurs mid-render. |
| Embedded TrueType fonts for cover page | Adds multi-megabyte binary bloat and cross-OS font-lookup risk; Standard-14 Helvetica is universally supported in ISO-32000 PDF viewers. |
