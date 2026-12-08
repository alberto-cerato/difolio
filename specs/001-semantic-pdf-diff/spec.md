# Feature Specification: Semantic Layout-Aware PDF Diff (`difolio`)

**Feature Branch**: `001-semantic-pdf-diff`

**Created**: 2026-12-07

**Status**: Draft

**Input**: User description: "Create a specification based on docs/difolio_project_specification.md"

## Clarifications

### Session 2026-12-07

- Q: When a page is inserted or removed in the middle of a document, how should `difolio` pair pages across the two PDFs? → A: Use content-aware alignment with edit-friendly pairing so mid-document insertions and deletions produce `"PAGE ADDED"` / `"PAGE DELETED"` placeholders while substantially edited pages remain paired side-by-side.
- Q: When an edit near the top of a page pushes an unchanged paragraph onto the next page, how should `difolio` handle that cross-page text movement? → A: Apply document-wide reflow suppression so unchanged text flowing across page breaks is not flagged as deleted + added, while gutter connectors remain scoped to blocks on the same spread and `--show-shifts` outlines moved blocks.
- Q: How should `difolio` decide whether an embedded image or vector drawing group has changed when comparing two PDFs? → A: Compare embedded raster images by decoded visual content (ignoring lossless recompression) plus bounding-box dimensions, and group contiguous non-trivial vector graphics while excluding hairline dividers and simple page borders.
- Q: What document size and execution-time target should `difolio` optimize for? → A: Standard documents (typical 20-page PDFs in under 5 seconds, reliably supporting up to 200 pages on a standard workstation), with 500+ page book-scale bounded-memory support tracked as a future improvement.
- Q: How should `difolio` behave when the target output path (such as default `diff.pdf`) already exists on disk? → A: Overwrite existing output files atomically only after generation succeeds (leaving any existing file intact on failure), and fail with exit code `1` if the output path resolves to either input PDF.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Side-by-Side Semantic Text Diff (Priority: P1)

A reviewer has two versions of a fixed-layout PDF document (`old.pdf` and `new.pdf`) and wants to inspect genuine content edits without being distracted by formatting reflows. They run `difolio old.pdf new.pdf -o diff.pdf` and open the generated comparison PDF in any standard PDF viewer. Each comparison page shows the original page on the left and the updated page on the right across a central gutter. Unchanged paragraphs that merely shifted down due to earlier edits remain clean and unhighlighted, while added text, deleted text, and word-level modifications are clearly marked with legible, transparent highlights and outer margin bars.

**Why this priority**: This is the core product value and viable MVP—delivering accurate, layout-preserving side-by-side semantic text comparison in a portable PDF output.

**Independent Test**: Can be fully tested by comparing two multi-paragraph PDFs where one inserts a paragraph, deletes a phrase, and modifies two words inside an existing line, then inspecting the generated `diff.pdf` to confirm side-by-side placement, reflow suppression on shifted paragraphs, addition/deletion styling, and two-tier macro/micro modification highlights.

**Acceptance Scenarios**:

1. **Given** `old.pdf` and `new.pdf` where a new paragraph is inserted near the top of Page 1 causing subsequent unchanged paragraphs to shift downward, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the inserted paragraph is highlighted on the right page with the Addition Fill and a right-margin vertical bar, and the shifted unchanged paragraphs are not highlighted as changed.
2. **Given** `old.pdf` and `new.pdf` where text is removed from `new.pdf`, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the left page keeps the deleted text legible with the Deletion Fill, a centered horizontal strikethrough, and a left-margin vertical bar, while the right page does not reflow and instead displays a horizontal hairline with an inward-pointing caret (`▸`) at the removal position.
3. **Given** `old.pdf` and `new.pdf` where two words inside a 15-word line are replaced, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the entire modified line is highlighted on both pages with the Modification Macro Fill and outer margin bars, the removed words on the left page receive Deletion Fill plus strikethrough, and the replacement words on the right page receive Addition Fill plus a bottom underline.
4. **Given** any highlighted text or vector content, **When** the user views `diff.pdf`, **Then** all highlight fills preserve 100% legibility of the underlying text and graphics via multiply blend mode or low-opacity transparency.

---

### User Story 2 - Interactive Summary Cover Page & Change Navigation (Priority: P2)

A reviewer comparing a multi-page document wants an immediate executive overview of what changed and a fast way to jump straight to pages that contain differences without scrolling through unchanged spreads. By default, `difolio` prepends a clean Summary Cover Page (`Page 1` of the output PDF) displaying document metadata, a diff scorecard, and a clickable table of changed pages. When a reviewer prefers only the comparison spreads, they can pass `--no-summary` to omit the cover page.

**Why this priority**: Rapid triage and navigation are essential for real-world multi-page documents once core spread diffing works.

**Independent Test**: Can be fully tested by comparing multi-page PDFs with changes on non-contiguous pages, verifying the cover page metadata, scorecard totals, and clickable internal link annotations in a PDF viewer, and verifying that `--no-summary` reduces output page count by 1.

**Acceptance Scenarios**:

1. **Given** two multi-page PDFs with differences on Pages 2 and 5, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** `diff.pdf` has `aligned_spread_count + 1` pages (equal to `max(pages(old), pages(new)) + 1` when pages are only modified, only inserted, or only deleted), with Page 1 showing the `difolio` title, input filenames, file sizes, page counts, generation timestamp, total counts of Additions, Deletions, Modifications, and Visual Asset Changes, and an Interactive Change Index listing Pages 2 and 5.
2. **Given** the generated Summary Cover Page in a standard PDF viewer, **When** the user clicks a page entry in the Interactive Change Index, **Then** the viewer navigates directly to that corresponding comparison spread.
3. **Given** two valid PDFs, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf --no-summary`, **Then** no cover page is generated and the output PDF contains exactly `aligned_spread_count` spreads (equal to `max(pages(old), pages(new))` when pages are only modified, only inserted, or only deleted).

---

### User Story 3 - Visual Asset Diffs, Structural Page Changes & Gutter Connectors (Priority: P3)

A reviewer comparing reports, brochures, or academic papers with embedded images, charts, vector diagrams, or inserted/removed pages needs visual changes and cross-page correspondences to be unmistakable. `difolio` detects added, removed, resized, or replaced embedded raster images and vector drawing groups using dashed bounding boxes with corner pill badges, pairs added or deleted whole pages with clearly labeled hatched placeholder pages, and draws subtle gutter connectors linking corresponding changed blocks between left and right pages (with an option to disable connectors via `--no-connectors`).

**Why this priority**: Real documents frequently combine text edits with figure replacements and page insertions/deletions; visual asset diffs and gutter connectors complete high-precision visual inspection.

**Independent Test**: Can be fully tested by comparing PDFs that replace an embedded image with a different image of identical dimensions, add/delete an entire page, and modify blocks that shifted vertically, verifying `IMG CHANGED` badges, `"PAGE ADDED"`/`"PAGE DELETED"` hatched placeholders, gutter connector splines, and connector suppression under `--no-connectors`.

**Acceptance Scenarios**:

1. **Given** `old.pdf` and `new.pdf` where an embedded image is replaced with a visually different image of identical dimensions, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the image is framed by a `1.5pt` dashed bounding box in the Asset Change Stroke color with a corner pill badge labeled `IMG CHANGED`.
2. **Given** `old.pdf` and `new.pdf` where an embedded image or distinct vector drawing group is added or removed, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the asset is framed by the dashed bounding box with a corner pill badge labeled `IMG ADDED` or `IMG REMOVED`, respectively.
3. **Given** `old.pdf` with 3 pages and `new.pdf` with 4 pages (one page inserted), **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the orphan added page is paired with a matching-dimension placeholder page containing a subtle diagonal hatch pattern and the centered label `"PAGE ADDED"` (and `"PAGE DELETED"` when a page is removed).
4. **Given** corresponding modified, added, or deleted blocks across left and right pages, **When** the user generates a comparison PDF with default options, **Then** low-opacity (`35%`–`40%`) curved splines or angled leader lines cross the central gutter connecting corresponding blocks; when `--no-connectors` is supplied, no gutter connectors are drawn.

---

### User Story 4 - Accessible Color-Blind Palette, Shift Visibility & Page Subsets (Priority: P4)

A color-vision-deficient user, someone printing in grayscale, or a reviewer investigating specific pages or subtle layout shifts wants customizable presentation without changing the underlying diff semantics. They can select `--palette colorblind` for a color-blind-safe palette reinforced with non-color geometric cues, enable `--show-shifts` to reveal unchanged blocks that moved position, or filter comparison output to selected pages using `--pages <range>`.

**Why this priority**: Accessibility and targeted inspection options broaden usability across diverse reviewers and large documents while building cleanly on the core diff and rendering pipeline.

**Independent Test**: Can be fully tested by running `difolio` with `--palette colorblind`, `--show-shifts`, and `--pages 1-2,4` independently and confirming the exact color palette plus non-color glyphs/strokes, dotted shift boxes for blocks moved more than `4pt`, and filtered spread output.

**Acceptance Scenarios**:

1. **Given** two PDFs with additions, deletions, modifications, and asset changes, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf --palette colorblind`, **Then** the output applies the Blue/Vermilion-Orange/Gold/Purple colorblind-safe palette and renders redundant non-color cues: solid underline + `+` margin glyph for additions, strikethrough + `-` margin glyph for deletions, dashed margin bar (`3pt` dash) for macro modifications, dotted bounding box (`2pt` dot) for asset changes, and thin solid spline for gutter connectors.
2. **Given** two PDFs where an unchanged text block shifts by more than `4pt`, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf --show-shifts`, **Then** a faint gray dotted bounding box (`1pt`, `#8C959F` at `30%` opacity) is drawn around the shifted unchanged block without highlighting it as a content edit.
3. **Given** two 10-page PDFs, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf --pages 1-5,8`, **Then** only spreads for pages 1, 2, 3, 4, 5, and 8 are generated and reflected in the summary cover page.

---

### User Story 5 - Portable, Predictable Command-Line Experience & Error Handling (Priority: P5)

A user running `difolio` on Linux, macOS, or Windows—either interactively or inside automated workflows—expects a simple, intuitive command with sensible defaults, deterministic results, clear error messages, and reliable exit codes without having to install external runtime tools.

**Why this priority**: Consistent cross-platform usability, clear diagnostics, and strict exit codes are required for trustworthy day-to-day and scripted operation.

**Independent Test**: Can be fully tested by invoking the CLI with omitted `-o` (verifying default `diff.pdf`), identical inputs (verifying exit code `0` and `0 changes found`), missing/corrupt/encrypted inputs (verifying `stderr` message and exit code `1`), invalid flags/arguments (verifying usage error on `stderr` and exit code `2`), and repeated runs producing deterministic output.

**Acceptance Scenarios**:

1. **Given** two valid PDFs and no `-o`/`--output` or `--palette` flags, **When** the user runs `difolio old.pdf new.pdf`, **Then** the tool writes the comparison PDF to `diff.pdf` using the `default` palette and exits with code `0`.
2. **Given** two identical PDFs, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the tool generates a valid side-by-side PDF whose summary cover page reports `0` changes across all categories and exits with code `0`.
3. **Given** a missing, unreadable, corrupt, or encrypted PDF path, **When** the user runs `difolio old.pdf new.pdf -o diff.pdf`, **Then** the tool prints a clear, actionable error message to `stderr`, does not leave behind a corrupt output file, and exits with code `1`.
4. **Given** missing required positional arguments, an unknown flag, an unsupported `--palette` value, or malformed `--pages` syntax, **When** the user runs `difolio`, **Then** the tool prints usage guidance and the specific argument error to `stderr` and exits with code `2`.

---

### Edge Cases

- **Different Page Dimensions or Orientations:** When `old.pdf` page N is Portrait and `new.pdf` page N is Landscape (or paper sizes differ such as Letter vs. A4), each page MUST scale and align cleanly within its half of the spread without distorting aspect ratio, and all diff highlights MUST map accurately onto the transformed page coordinates.
- **Multi-Column Layouts:** Two-column or multi-column pages (such as academic papers or newsletters) MUST extract and compare text in column-aware reading order rather than reading horizontally across column gaps.
- **Running Headers & Footers:** Repeated running headers or footers (for example, `"Page 1 of 10"` changing to `"Page 1 of 11"`) MUST be diffed in place without causing cascading false modifications across the page body text.
- **Empty / Blank Pages:** Pages containing zero text spans and zero visual assets MUST render cleanly without crashes, empty bounding-box failures, or layout distortion.
- **Raster-Only / Scanned Pages:** Pages without native PDF text layers MUST be evaluated as visual assets (no OCR attempted) and flagged with asset change indicators when their visual content differs.
- **Identical Documents:** Comparing identical PDFs MUST still produce a valid, readable output PDF showing `0` changes on the summary page and exit with code `0`.
- **Page Subset Boundaries (`--pages`):** Malformed `--pages` syntax (e.g., non-numeric tokens, `0`, or reversed ranges like `5-2`) MUST fail with a usage error on `stderr` and exit code `2`. When syntactically valid ranges partially exceed the document length, the tool MUST process all valid overlapping pages; when a syntactically valid range selects zero pages in either input document, the tool MUST print a clear error to `stderr` and exit with code `1`.
- **Existing & Unwritable Output Destination:** If the target `-o`/`--output` path already exists, the tool MUST overwrite it atomically only after output generation succeeds (leaving any pre-existing file untouched on failure). If the output path resolves to either input file (`old.pdf` or `new.pdf`) or cannot be created/written (e.g., permission denied or missing parent directory), the tool MUST report a clear `stderr` error and exit with code `1`.

## Requirements *(mandatory)*

### Functional Requirements

#### Document Layout & Spread Geometry
- **FR-001**: The tool MUST render each comparison spread onto a double-width landscape sheet whose width equals `left_page.width + gutter_width + right_page.width` and whose height equals `max(left_page.height, right_page.height)`.
- **FR-002**: The tool MUST place `old.pdf` on the left side of each spread and `new.pdf` on the right side, separated by a central gutter between `24pt` and `36pt` wide containing a subtle vertical center divider line (`0.5pt`, `#D0D7DE`).
- **FR-003**: The tool MUST align pages using content-aware sequence alignment with edit-friendly pairing: mid-document or trailing inserted/deleted pages MUST be paired with a matching-dimension placeholder page containing a subtle diagonal hatch pattern and the centered label `"PAGE ADDED"` (for an added page) or `"PAGE DELETED"` (for a deleted page), while substantially edited pages in corresponding positions MUST remain paired side-by-side rather than splitting into separate deleted and added spreads.
- **FR-004**: When corresponding pages have different dimensions or orientations (e.g., Portrait vs. Landscape or Letter vs. A4), the tool MUST fit and align each page cleanly inside its half of the spread without distorting aspect ratio and MUST map all highlight and connector coordinates accurately.
- **FR-005**: The tool MUST preserve column boundaries when determining text reading order on multi-column pages so text is never compared horizontally across column gaps.

#### Semantic Diffing & Reflow Suppression
- **FR-006**: The tool MUST perform document-wide semantic text comparison on native PDF text layers and suppress pure reflow shifts: unchanged text blocks that only moved coordinates within a page or flowed across page breaks due to upstream edits MUST NOT be highlighted as content changes.
- **FR-007**: When `--show-shifts` is enabled, the tool MUST draw a faint gray dotted bounding box (`1pt`, `#8C959F` at `30%` opacity) around unchanged blocks whose coordinates shifted beyond `4pt` on the same page or that reflowed onto a different page.
- **FR-008**: All diff highlight fills MUST use multiply blend mode (or `20%`–`25%` alpha transparency matching the selected palette) so underlying text and vector graphics remain 100% legible.
- **FR-009**: For **Additions** (right page only), the tool MUST fill the bounding box of added words or lines with the Addition Fill color and draw a solid `3pt`-wide vertical bar in the outer right margin using the Addition Stroke color spanning the vertical height of the addition.
- **FR-010**: For **Deletions**, the tool MUST keep the deleted text fully visible on the left page, fill its bounding box with the Deletion Fill color, draw a `1pt` horizontal strikethrough line in the Deletion Stroke color through the vertical midpoint of the text, and draw a `3pt`-wide vertical bar in the outer left margin in the Deletion Stroke color without reflowing the right page or drawing horizontal deletion hairlines across it.
- **FR-011**: For **Modifications** (changed lines or blocks), the tool MUST highlight only the changed words (without full-line yellow macro fills) paired with red/green (or colorblind-equivalent) outer margin bars:
  - **Left page:** Highlight removed/replaced words with Deletion Fill plus a horizontal strikethrough (`1pt`), paired with a `3pt`-wide vertical bar in the outer left margin in Deletion Stroke.
  - **Right page:** Highlight replacement words with Addition Fill plus a `1pt` bottom underline in Addition Stroke, paired with a `3pt`-wide vertical bar in the outer right margin in Addition Stroke.
- **FR-012**: For **Visual Assets** (embedded raster images and contiguous non-trivial vector drawing groups, excluding hairline rules and simple page borders), the tool MUST compare embedded images by decoded visual content (ignoring lossless re-encoding differences) and bounding-box dimensions, detect modified, resized, added, or removed assets—including an embedded image replaced by a different image of identical dimensions—and render a `1.5pt` dashed bounding box in the Asset Change Stroke color paired with a compact corner pill badge (`IMG CHANGED`, `IMG ADDED`, or `IMG REMOVED`).
- **FR-013**: Gutter connectors MUST be disabled by default; when `--show-connectors` is provided, the tool MUST draw low-opacity (`35%`–`40%`) cubic Bézier splines across the inner page margins and central gutter connecting corresponding modified, added, or deleted blocks directly from the right edge of the left-page text to the left edge of the right-page text (ignoring empty page margins) on the same comparison spread.

#### Summary Cover Page & PDF Metadata
- **FR-014**: By default, the tool MUST prepend a Summary Cover Page (`Page 1` of the output PDF) containing:
  - Header and metadata: `difolio` title, input filenames, file sizes, page counts, generation timestamp, and a clickable external URI link in the top header pointing to the project issue tracker (`https://github.com/alberto-cerato/difolio/issues`) for easy bug reporting.
  - Diff Scorecard and Visual Legend: total counts of Additions, Deletions, Modifications, and Visual Asset Changes, plus a palette-aware visual legend.
  - Interactive Change Index: a table of pages containing changes where each entry is a clickable internal PDF link annotation jumping directly to its corresponding spread, paginating onto continuation index pages when changed spreads exceed Page 1 capacity.
- **FR-015**: When `--no-summary` is provided, the tool MUST omit the Summary Cover Page so the output PDF contains only the comparison spreads.
- **FR-022**: Every generated comparison PDF (with or without `--no-summary`) MUST embed standard PDF Document Information (`/Info`) metadata setting `/Creator` and `/Producer` to `"Generated by difolio <version>"` (e.g., `"Generated by difolio v0.1.0"`, or `"Generated by difolio (dev)"` for unversioned local builds), along with `/Title`, `/Subject`, and deterministic `/CreationDate`/`/ModDate` derived from the report generation timestamp.

#### Color Palettes & Accessibility
- **FR-016**: Under `--palette default` (the default, derived from GitHub Primer semantic diff hues), the tool MUST apply:
  - Addition: fill `#2EA043` (`22%` opacity), stroke `#1A7F37` (`100%`), plus `+` margin glyph.
  - Deletion: fill `#F85149` (`22%` opacity), stroke `#CF222E` (`100%`), plus strikethrough and `-` margin glyph.
  - Asset Change: transparent fill, stroke `#8250DF` (`100%`), plus dotted bounding box (`2pt` dot).
  - Gutter Connector (`--show-connectors`): transparent fill, stroke `#6E7781` (`35%`).
- **FR-017**: Under `--palette colorblind` (derived from Masataka Okabe & Kei Ito, *Color Universal Design*, 2002/2008; Bang Wong, *Points of view: Color blindness*, *Nature Methods* 8, 441, 2011; and WCAG 2.1 SC 1.4.1 *Use of Color*), the tool MUST apply:
  - Addition: fill `#0072B2` (`22%` opacity), stroke `#004C7A` (`100%`), plus solid underline and `+` margin glyph.
  - Deletion: fill `#D55E00` (`22%` opacity), stroke `#9E4200` (`100%`), plus strikethrough and `-` margin glyph.
  - Asset Change: transparent fill, stroke `#CC79A7` (`100%`), plus dotted bounding box (`2pt` dot).
  - Gutter Connector (`--show-connectors`): transparent fill, stroke `#57606A` (`40%`), plus thin solid spline.

#### CLI Interface, Portability & Scope Boundaries
- **FR-018**: The tool MUST support the command interface `difolio <old.pdf> <new.pdf> [options]` with flags `-o`/`--output <path>` (default `diff.pdf`), `--palette <default|colorblind>` (default `default`), `--no-summary`, `--show-connectors`, `--show-shifts`, and `--pages <range>` (supporting single pages and inclusive ranges such as `1-5,8`).
- **FR-019**: The tool MUST overwrite an existing output file atomically only upon successful generation (never leaving a partial or corrupt file on failure), MUST reject an output path that resolves to either input PDF with exit code `1`, and MUST return exit code `0` upon successful comparison (regardless of whether differences were found), exit code `1` for runtime or I/O errors (such as missing, unreadable, corrupt, or encrypted PDFs, or unwritable output paths), and exit code `2` for invalid CLI arguments, writing all error messages to `stderr`.
- **FR-020**: The tool MUST run as a self-contained portable executable across Linux, macOS, and Windows with no external runtime dependencies and MUST produce valid, standards-compliant, deterministic PDF output readable in standard PDF viewers.
- **FR-021**: The tool MUST strictly exclude explicit non-goals: no 1-page merged/overlay view, no OCR for scanned documents, no interactive GUI or web viewer, and no PDF editing or patch-merging capabilities.

### Key Entities *(include if feature involves data)*

- **Source Document**: An input PDF (`old.pdf` or `new.pdf`) with filename, file size, page count, and ordered sequence of pages.
- **Document Page**: A single fixed-layout page possessing dimensions (width, height), orientation, ordered text blocks/lines/words with bounding boxes, and visual assets (embedded raster images and vector drawing groups) with content fingerprints and bounding boxes.
- **Text Block / Line / Token**: Hierarchical native text units in column-aware reading order, each carrying normalized text content and page-space bounding geometry used for semantic diffing and reflow detection.
- **Visual Asset**: A non-text graphical element (embedded raster image or contiguous non-trivial vector drawing group, excluding hairline dividers and simple page borders) identified by bounding box and decoded visual/structural content signature to detect additions, removals, resizes, or replacements without flagging lossless recompression.
- **Page Alignment / Comparison Spread**: A pairing of a baseline page (or `"PAGE ADDED"` placeholder) on the left and a target page (or `"PAGE DELETED"` placeholder) on the right across a central gutter, together with its diff annotations, margin indicators, shift indicators, and gutter connectors.
- **Diff Change Record**: A classified semantic difference (Addition, Deletion, Modification with macro/micro spans, Visual Asset Change, or Shift) associated with source/target coordinates and aggregated into page-level and document-level scorecard counts.
- **Summary Cover Page**: The optional leading page summarizing comparison metadata, aggregate Diff Scorecard totals, and an Interactive Change Index linking to each spread with changes.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Running `difolio old.pdf new.pdf -o out.pdf` produces a valid, non-corrupt PDF viewable in standard PDF readers with exact page count `aligned_spread_count + 1` by default and `aligned_spread_count` when `--no-summary` is passed (matching `max(pages(old), pages(new)) + 1` / `max(pages(old), pages(new))` whenever documents differ only by edits, only by insertions, or only by deletions).
- **SC-002**: 100% of page entries listed in the Summary Cover Page's Interactive Change Index navigate directly to the corresponding comparison spread when clicked in standard PDF viewers.
- **SC-003**: Inserting a paragraph that shifts subsequent unchanged paragraphs downward on a page produces `0` false content-change highlights on those shifted unchanged paragraphs (100% reflow suppression accuracy on unchanged text blocks).
- **SC-004**: Modifying two words within a 15-word line keeps unchanged words unhighlighted while marking only the 2 removed words (Deletion Fill + strikethrough + left margin bar) and 2 replacement words (Addition Fill + underline + right margin bar).
- **SC-005**: Running with `--palette colorblind` applies all specified Blue/Vermilion-Orange/Gold/Purple colors and renders 100% of the required non-color cues (`+`/`-` margin glyphs, solid underline, strikethrough, `3pt` dashed margin bars, and `2pt` dotted asset boxes).
- **SC-006**: Replacing an embedded image with a different image of identical dimensions is detected with 100% reliability and marked with the dashed `IMG CHANGED` bounding box and pill badge.
- **SC-007**: All edge cases—identical PDFs, blank pages, added/deleted pages, Portrait-vs.-Landscape spreads, multi-column academic layouts, and corrupt/missing/invalid inputs—complete cleanly with accurate exit codes (`0`, `1`, or `2`) and zero crashes.
- **SC-008**: A first-time user can generate a readable side-by-side comparison PDF using a single command (`difolio old.pdf new.pdf`) in under 30 seconds with zero external software prerequisites across Linux, macOS, and Windows.
- **SC-009**: Typical 20-page PDF comparisons complete in under 5 seconds, and documents up to 200 pages complete reliably on a standard workstation without excessive memory growth.

## Assumptions

- **Default Gutter Width**: A default gutter width of `30pt` (midpoint of the specified `24pt`–`36pt` range) is used unless layout constraints dictate otherwise within `24pt`–`36pt`.
- **Default Reflow Shift Threshold**: `4pt` (Euclidean or axis displacement threshold) is used as the default cutoff for displaying `--show-shifts` outlines on unchanged blocks.
- **Page Range Semantics (`--pages`)**: Page numbers in `--pages <range>` (e.g., `1-5,8`) are 1-based inclusive indices referencing spread/page sequence numbers; duplicates are deduplicated and output spreads are ordered ascending.
- **Summary Cover Page Size**: The Summary Cover Page uses a standard landscape page size matching the first comparison spread (or standard US Letter landscape when no spreads exist) for visual consistency when browsing the output PDF.
- **Timestamp Determinism**: While the Summary Cover Page displays a generation timestamp per specification, all structural ordering of pages, objects, links, and diff annotations is deterministic for identical inputs.
- **Encrypted PDFs**: Password-protected or encrypted PDFs that cannot be read without credentials are treated as unreadable runtime inputs (clear `stderr` error and exit code `1`), since password prompts/decryption flags are outside the defined CLI surface.
- **Header & Footer Behavior**: Running headers and footers are diffed normally in place as stated in the specification; automatic header/footer suppression is not enabled by default.
- **Document Scale & Bounded-Memory Streaming**: Supports book-scale documents (500+ pages) with bounded peak memory via page-by-page streaming extraction (`extract.StreamDocument`), immediate release of decoded page/image/CMap/Form stream buffers and raw text spans after layout analysis, rolling 2-row page-alignment DP, and immediate drop of uncompressed `StreamDict.Content` buffers once encoded into `Raw`.
