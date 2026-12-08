---

description: "Actionable, dependency-ordered implementation tasks for difolio (001-semantic-pdf-diff)"
---

# Tasks: Semantic Layout-Aware PDF Diff (`difolio`)

**Input**: Design documents from `/specs/001-semantic-pdf-diff/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md), [contracts/cli-contract.md](contracts/cli-contract.md), [quickstart.md](quickstart.md)

**Tests**: Unit and integration tests are REQUIRED per [constitution.md](../../.specify/memory/constitution.md) (Principle V) and [AGENTS.md](../../AGENTS.md), using pure-Go synthetic fixtures in `internal/testpdf` and verified with `go test -race ./...`.

**Organization**: Tasks are grouped by user story (`US1`–`US5`) in priority order so each story can be implemented, tested, and verified independently.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: User story label (`[US1]`–`[US5]`), used only in User Story phases
- Exact file paths are included in every task description; constrained entity fields cite `data-model.md` (`Entity.field`)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Initialize the pure-Go module, dependencies, repository layout, ignore rules, and cross-OS CI workflow.

- [X] T001 Initialize Go module (`github.com/alberto-cerato/difolio`) and add pure-Go dependencies (`github.com/pdfcpu/pdfcpu`, `github.com/spf13/pflag`) in `go.mod` and `go.sum`
- [X] T002 [P] Create root `.gitignore` excluding compiled binaries (`difolio`, `*.exe`), generated diff PDFs (`diff.pdf`), coverage outputs, and editor swap files in `.gitignore`
- [X] T003 [P] Create Go directory structure (`cmd/difolio`, `internal/cli`, `internal/model`, `internal/palette`, `internal/extract`, `internal/layout`, `internal/diff`, `internal/render`, `internal/testpdf`) per `plan.md`
- [X] T004 [P] Add cross-platform GitHub Actions CI workflow running `gofmt -l .`, `go vet ./...`, `go test -race ./...` on `ubuntu-latest`, `macos-latest`, and `windows-latest`, plus `CGO_ENABLED=0` cross-builds (`linux`/`darwin`/`windows` × `amd64`/`arm64`) in `.github/workflows/ci.yml`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core geometry/domain models, sentinel errors, PDF opener, deterministic atomic writer, and pure-Go test fixture generator required before any user story begins.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T005 Implement geometry primitives (`Rect`, `Point`, `PageTransform`) with zero-area/empty-box safety guards and coordinate helpers citing `data-model.md` (`Rect.X`, `Rect.Y`, `Rect.Width`, `Rect.Height`, `PageTransform.Scale`, `PageTransform.OffsetX`, `PageTransform.OffsetY`, `PageTransform.PageHeight`) in `internal/model/geometry.go`
- [X] T006 [P] Implement document, text, and visual-asset domain structs (`Document`, `Page`, `TextSpan`, `Word`, `TextLine`, `TextBlock`, `AssetKind`, `VisualAsset`) citing `data-model.md` (`Document.Path`, `Document.FileName`, `Document.FileSize`, `Document.Pages`, `Page.Number`, `Page.Width`, `Page.Height`, `Page.Rotation`, `Page.CropBox`, `Page.Blocks`, `Page.Assets`, `TextSpan.Text`, `TextSpan.BBox`, `TextSpan.FontName`, `TextSpan.FontSize`, `TextSpan.BaselineY`, `Word.Text`, `Word.Normalized`, `Word.BBox`, `Word.LineIndex`, `TextLine.Words`, `TextLine.Text`, `TextLine.BBox`, `TextLine.FontSize`, `TextBlock.ID`, `TextBlock.PageNumber`, `TextBlock.ColumnIndex`, `TextBlock.Lines`, `TextBlock.Text`, `TextBlock.NormalizedHash`, `TextBlock.BBox`, `VisualAsset.ID`, `VisualAsset.PageNumber`, `VisualAsset.Kind`, `VisualAsset.BBox`, `VisualAsset.PixelWidth`, `VisualAsset.PixelHeight`, `VisualAsset.VisualDigest`) in `internal/model/document.go`
- [X] T007 [P] Implement `Color` and `Palette` types with `default` palette lookup (`Lookup(name string)`) citing `data-model.md` (`Color.R`, `Color.G`, `Color.B`, `Color.Alpha`, `Palette.Name`, `Palette.AdditionFill`, `Palette.AdditionStroke`, `Palette.DeletionFill`, `Palette.DeletionStroke`, `Palette.ModificationFill`, `Palette.ModificationStroke`, `Palette.AssetStroke`, `Palette.ConnectorStroke`, `Palette.ShiftStroke`, `Palette.DividerStroke`) in `internal/palette/palette.go`
- [X] T008 [P] Implement pure-Go synthetic PDF fixture builder supporting multi-page, multi-column, Portrait/Landscape, blank, embedded-image, vector-drawing, corrupt, and encrypted test fixtures in `internal/testpdf/builder.go`
- [X] T009 Implement `pdfcpu` PDF reader with sentinel errors (`ErrEncryptedPDF`, `ErrCorruptPDF`, `ErrFileNotFound`), context-aware I/O, and `/CropBox`/`/MediaBox`/`/Rotate` page metadata normalization citing `data-model.md` (`Document.Path`, `Document.FileName`, `Document.FileSize`, `Page.Number`, `Page.Width`, `Page.Height`, `Page.Rotation`, `Page.CropBox`) in `internal/extract/reader.go`
- [X] T010 Implement deterministic PDF writer with sorted dictionary/resource serialization, input-file overwrite protection (`os.SameFile` / canonical path check), and atomic temp-file + `Sync` + `Close` + `os.Rename` replacement in `internal/render/writer.go`
- [X] T011 [P] Add table-driven unit tests for geometry zero-area/empty/IoU/transform guards in `internal/model/geometry_test.go`
- [X] T012 [P] Add table-driven unit tests for `default` palette hex/alpha values and invalid palette rejection in `internal/palette/palette_test.go`

**Checkpoint**: Foundation ready — `go test -race ./...` passes on core models, palette, PDF opener, atomic writer, and test fixture builder. User story implementation can now begin.

---

## Phase 3: User Story 1 - Side-by-Side Semantic Text Diff (Priority: P1) 🎯 MVP

**Goal**: Deliver the core end-to-end semantic side-by-side PDF text comparison (`difolio old.pdf new.pdf -o diff.pdf`) with column-aware reading order, document-wide reflow suppression, legible multiply/alpha highlight fills, additions, deletions (including right-page hairline + `▸` caret without target reflow), and two-tier macro/micro word modifications.

**Independent Test**: Compare synthetic multi-paragraph PDFs where one inserts a paragraph near the top of Page 1 (pushing subsequent unchanged paragraphs down and across page breaks), deletes a phrase, and modifies two words inside a 15-word line; verify valid output PDF, zero highlights on shifted unchanged paragraphs, proper addition/deletion/caret rendering, and exact macro/micro modification highlights.

### Implementation for User Story 1

- [X] T013 [P] [US1] Implement `/ToUnicode` CMap (`beginbfchar`/`beginbfrange`) and standard PDF encoding (`/Differences`, WinAnsi, MacRoman, PDFDocEncoding, Identity-H) decoder in `internal/extract/cmap.go`
- [X] T014 [US1] Implement PDF content-stream interpreter (`q`/`Q`, `cm`, `BT`/`ET`, `Tm`/`Td`/`TD`/`T*`, `Tf`/`Tc`/`Tw`/`Tz`/`TL`/`Ts`, `Tj`/`TJ`/`'`/`"`, recursive Form XObject `Do`, font `/Widths`/`/W` metrics) emitting canonical top-down `TextSpan` runs citing `data-model.md` (`TextSpan.Text`, `TextSpan.BBox`, `TextSpan.FontName`, `TextSpan.FontSize`, `TextSpan.BaselineY`) in `internal/extract/stream.go`
- [X] T015 [P] [US1] Implement word tokenization, same-baseline line clustering, and recursive XY-Cut multi-column reading order citing `data-model.md` (`Word.Text`, `Word.Normalized`, `Word.BBox`, `Word.LineIndex`, `TextLine.Words`, `TextLine.Text`, `TextLine.BBox`, `TextLine.FontSize`) in `internal/layout/order.go`
- [X] T016 [US1] Implement semantic paragraph (`TextBlock`) grouping, deterministic block IDs, and normalized SHA-256 hashing citing `data-model.md` (`TextBlock.ID`, `TextBlock.PageNumber`, `TextBlock.ColumnIndex`, `TextBlock.Lines`, `TextBlock.Text`, `TextBlock.NormalizedHash`, `TextBlock.BBox`, `Page.Blocks`) in `internal/layout/blocks.go`
- [X] T017 [US1] Implement document-wide block LCS reflow suppression, unmatched hunk similarity pairing, two-tier macro/micro word-level Myers diff, and right-page deletion target-Y interpolation citing `data-model.md` (`ChangeKind`, `RegionAnnotation.Boxes`, `RegionAnnotation.MarginSpan`, `DeletionAnnotation.LeftBoxes`, `DeletionAnnotation.LeftMarginSpan`, `DeletionAnnotation.RightTargetY`, `DeletionAnnotation.HasRightTarget`, `ModificationAnnotation.LeftMacroBoxes`, `ModificationAnnotation.RightMacroBoxes`, `ModificationAnnotation.LeftMarginSpan`, `ModificationAnnotation.RightMarginSpan`, `ModificationAnnotation.LeftMicroDeletions`, `ModificationAnnotation.RightMicroAdditions`, `SpreadDiff.Additions`, `SpreadDiff.Deletions`, `SpreadDiff.Modifications`, `SpreadDiff.Shifts`) in `internal/diff/text.go`
- [X] T018 [US1] Implement baseline `Compare` orchestrator producing `DiffResult` and paired `SpreadDiff` records citing `data-model.md` (`DiffResult.OldMeta`, `DiffResult.NewMeta`, `DiffResult.GeneratedAt`, `DiffResult.Spreads`, `SpreadDiff.SpreadIndex`, `SpreadDiff.Kind`, `SpreadDiff.OldPage`, `SpreadDiff.NewPage`) in `internal/diff/compare.go`
- [X] T019 [P] [US1] Implement source-page-to-Form-XObject importer with deep `/Resources` cloning, `/Contents` stream concatenation, and `/Rotate` matrix normalization in `internal/render/xobject.go`
- [X] T020 [US1] Implement double-width landscape spread canvas composition (`width = left + gutter + right`, `height = max(leftH, rightH)`), aspect-ratio-preserving mixed-dimension/orientation alignment (`PageTransform`), and `0.5pt` `#D0D7DE` center gutter divider citing `data-model.md` (`Config.GutterWidth`, `PageTransform.Scale`, `PageTransform.OffsetX`, `PageTransform.OffsetY`, `PageTransform.PageHeight`) in `internal/render/spread.go`
- [X] T021 [US1] Implement multiply/alpha ExtGState highlight overlays for Additions (fill + `3pt` right margin bar), Deletions (fill + `1pt` midpoint strikethrough + `3pt` left margin bar + right-page `1pt` hairline and `▸` caret), and two-tier Modifications (macro fill + outer margin bars + micro deletion strikethrough + micro addition `1pt` underline) in `internal/render/overlays.go`
- [X] T022 [US1] Wire minimal CLI argument parsing (`<old.pdf> <new.pdf>`, `-o`/`--output`), pipeline orchestration (`extract` → `layout` → `diff` → `render`), and thin `main` entrypoint citing `data-model.md` (`Config.OldPath`, `Config.NewPath`, `Config.OutputPath`, `Config.GutterWidth`, `Config.ShiftThreshold`) in `internal/cli/args.go`, `internal/cli/run.go`, and `cmd/difolio/main.go`

### Tests for User Story 1

- [X] T023 [P] [US1] Add table-driven unit tests for CMap decoding, text-run extraction, rotated pages, and Form XObject recursion in `internal/extract/extract_test.go`
- [X] T024 [P] [US1] Add table-driven unit tests for single-column, two-column academic reading order, blank pages, and block grouping in `internal/layout/layout_test.go`
- [X] T025 [P] [US1] Add unit tests for intra-page and cross-page reflow suppression (`SC-003`), two-word modification inside a 15-word line (`SC-004`), deletion caret Y interpolation, and running header/footer localization in `internal/diff/diff_test.go`
- [X] T026 [US1] Add end-to-end render & `pdfcpu` validation tests verifying valid spread PDF output, ExtGState multiply fills, mixed Portrait/Landscape scaling, and atomic write safety in `internal/render/render_test.go`

**Checkpoint**: User Story 1 (MVP) is fully functional and independently verified via `go test -race ./...`.

---

## Phase 4: User Story 2 - Interactive Summary Cover Page & Change Navigation (Priority: P2)

**Goal**: Prepend an auto-generated Page 1 Summary Cover Page with document metadata, Diff Scorecard, and an Interactive Change Index whose entries are clickable internal PDF link annotations jumping straight to each changed spread, with `--no-summary` to omit it.

**Independent Test**: Compare multi-page PDFs with edits on Pages 2 and 5, verify `page_count == aligned_spread_count + 1`, verify Page 1 displays metadata, accurate scorecard totals, and valid `/Subtype /Link` `/Dest` annotations targeting Spread 2 and Spread 5 indirect page refs, and verify `--no-summary` reduces output page count by 1.

### Implementation for User Story 2

- [X] T027 [US2] Populate aggregate `Scorecard` and per-spread `PageChangeSummary` totals (Additions, Deletions, Modifications, Visual Asset Changes, including `0` for identical PDFs) citing `data-model.md` (`DiffResult.Scorecard`, `Scorecard.Additions`, `Scorecard.Deletions`, `Scorecard.Modifications`, `Scorecard.VisualAssetChanges`, `SpreadDiff.Summary`) in `internal/diff/compare.go`
- [X] T028 [US2] Implement Summary Cover Page renderer using Standard-14 Helvetica typography with header/metadata (title, filenames, file sizes, page counts, timestamp), 4-category Diff Scorecard, and Interactive Change Index rows emitting `/Subtype /Link` annotations with `/Dest [spreadPageRef /Fit]` in `internal/render/summary.go`
- [X] T029 [US2] Wire `--no-summary` CLI flag and conditional cover-page prepending (plus injectable clock for deterministic tests) citing `data-model.md` (`Config.NoSummary`, `DiffResult.GeneratedAt`) in `internal/cli/args.go`, `internal/cli/run.go`, and `internal/render/writer.go`

### Tests for User Story 2

- [X] T030 [P] [US2] Add unit tests verifying `Scorecard` aggregation (changed vs. identical PDFs) in `internal/diff/diff_test.go`
- [X] T031 [US2] Add render tests verifying Page 1 Summary Cover Page content, clickable `/Subtype /Link` `/Dest` indirect page object references (`SC-002`), and `--no-summary` page count (`SC-001`) in `internal/render/render_test.go`

**Checkpoint**: User Stories 1 and 2 both work independently and pass all tests.

---

## Phase 5: User Story 3 - Visual Asset Diffs, Structural Page Changes & Gutter Connectors (Priority: P3)

**Goal**: Detect embedded raster image changes (including same-dimension image replacement while ignoring lossless recompression) and non-trivial vector drawing group changes, align mid-document/trailing added or deleted pages with diagonally hatched `"PAGE ADDED"`/`"PAGE DELETED"` placeholders, and draw low-opacity gutter connector splines (toggleable via `--no-connectors`).

**Independent Test**: Compare PDFs that replace an embedded image with a different image of identical dimensions, insert a page in the middle of a multi-page document, and modify blocks that shifted vertically on the same spread; verify `IMG CHANGED`/`IMG ADDED`/`IMG REMOVED` badges, `"PAGE ADDED"`/`"PAGE DELETED"` hatched placeholders, gutter splines, and connector omission with `--no-connectors`.

### Implementation for User Story 3

- [X] T032 [P] [US3] Implement embedded raster image extraction (Image XObjects + `BI..EI` inline images, pure-Go pixel decoding for JPEG/Flate/LZW/raw RGB/Gray/CMYK with canonical RGBA SHA-256 visual digest) and Union-Find clustering of non-trivial vector paths (filtering hairline dividers and full-page frame borders) citing `data-model.md` (`VisualAsset.ID`, `VisualAsset.PageNumber`, `VisualAsset.Kind`, `VisualAsset.BBox`, `VisualAsset.PixelWidth`, `VisualAsset.PixelHeight`, `VisualAsset.VisualDigest`, `Page.Assets`) in `internal/extract/assets.go`
- [X] T033 [P] [US3] Implement weighted Needleman-Wunsch content-aware page alignment (`sim ∈ [0,1]` combining word-multiset similarity and visual-asset overlap, edit-friendly gap penalty `-0.15`) citing `data-model.md` (`SpreadKind`, `SpreadDiff.SpreadIndex`, `SpreadDiff.Kind`, `SpreadDiff.OldPage`, `SpreadDiff.NewPage`) in `internal/diff/align.go`
- [X] T034 [P] [US3] Implement per-spread visual asset matching classifying unchanged, `IMG CHANGED`, `IMG ADDED`, and `IMG REMOVED` assets citing `data-model.md` (`AssetAnnotation.Side`, `AssetAnnotation.LeftBBox`, `AssetAnnotation.RightBBox`, `AssetAnnotation.Badge`, `SpreadDiff.AssetChanges`) in `internal/diff/assets.go`
- [X] T035 [P] [US3] Implement same-spread gutter connector anchor calculation for modified, added, and deleted block correspondences citing `data-model.md` (`GutterConnector.LeftY`, `GutterConnector.RightY`, `GutterConnector.Kind`, `SpreadDiff.Connectors`) in `internal/diff/connectors.go`
- [X] T036 [US3] Integrate content-aware page alignment, per-spread visual asset diffing, and gutter connectors into `Compare` in `internal/diff/compare.go`
- [X] T037 [US3] Implement matching-dimension diagonally hatched placeholder pages with centered `"PAGE ADDED"` / `"PAGE DELETED"` labels in `internal/render/spread.go`
- [X] T038 [US3] Implement `1.5pt` dashed visual-asset bounding boxes with corner pill badges (`IMG CHANGED`, `IMG ADDED`, `IMG REMOVED`) and low-opacity (`35%`–`40%`) cubic Bézier gutter connector splines in `internal/render/overlays.go`
- [X] T039 [US3] Wire `--no-connectors` flag through CLI config and renderer citing `data-model.md` (`Config.NoConnectors`) in `internal/cli/args.go`, `internal/cli/run.go`, and `internal/render/writer.go`

### Tests for User Story 3

- [X] T040 [P] [US3] Add unit tests for lossless-recompressed vs. pixel-changed same-dimension images (`SC-006`), hairline/border filtering, and vector path clustering in `internal/extract/extract_test.go`
- [X] T041 [P] [US3] Add table-driven unit tests for mid-document page insertion, page deletion, simultaneous delete+insert, and heavily edited page pairing (no false split), plus asset matching and same-spread-only gutter connectors in `internal/diff/diff_test.go`
- [X] T042 [US3] Add render tests verifying hatched `"PAGE ADDED"`/`"PAGE DELETED"` placeholders, `IMG CHANGED`/`IMG ADDED`/`IMG REMOVED` badges, cubic Bézier connectors, and `--no-connectors` suppression in `internal/render/render_test.go`

**Checkpoint**: User Stories 1, 2, and 3 all work independently and pass all tests.

---

## Phase 6: User Story 4 - Accessible Color-Blind Palette, Shift Visibility & Page Subsets (Priority: P4)

**Goal**: Support `--palette colorblind` with the Okabe-Ito color scheme and redundant non-color geometric cues, `--show-shifts` dotted outlines for unchanged blocks moved `> 4pt` or across pages, and `--pages <range>` spread subset filtering.

**Independent Test**: Run `difolio` with `--palette colorblind`, `--show-shifts`, and `--pages 1-2,4` independently; verify Blue/Vermilion/Gold/Purple fills/strokes and `+`/`-` margin glyphs, dashed modification bars, and dotted asset boxes (`SC-005`), faint gray dotted shift boxes for shifted unchanged blocks, and exact page-subset filtering + summary cover page reflection.

### Implementation for User Story 4

- [X] T043 [P] [US4] Implement `--palette colorblind` Okabe-Ito/Wong color values and non-color cue fields citing `data-model.md` (`Palette.Name`, `Palette.AdditionFill`, `Palette.AdditionStroke`, `Palette.DeletionFill`, `Palette.DeletionStroke`, `Palette.ModificationFill`, `Palette.ModificationStroke`, `Palette.AssetStroke`, `Palette.ConnectorStroke`, `Palette.AdditionUnderline`, `Palette.AdditionMarginGlyph`, `Palette.DeletionMarginGlyph`, `Palette.ModificationMarginDash`, `Palette.AssetDashPattern`) in `internal/palette/palette.go`
- [X] T044 [P] [US4] Implement `--pages <range>` EBNF grammar parser, deduplication, ascending sort, and syntax validation (exit code `2` on invalid syntax) citing `data-model.md` (`Config.PageRange`, `Config.PaletteName`, `Config.ShowShifts`) and `contracts/cli-contract.md` in `internal/cli/args.go`
- [X] T045 [US4] Apply `--pages` spread subset filtering (recomputing `Scorecard` and `Interactive Change Index` for selected spreads, returning sentinel runtime error for zero-overlap selections per exit code `1`) in `internal/diff/compare.go`
- [X] T046 [US4] Render colorblind redundant non-color cues (solid addition underline, `+`/`-` margin glyphs, `3pt` dashed modification margin bars, `2pt` dotted asset bounding boxes) and `--show-shifts` faint gray dotted outlines (`1pt`, `#8C959F`, `30%` opacity) in `internal/render/overlays.go` and wire options in `internal/cli/run.go`

### Tests for User Story 4

- [X] T047 [P] [US4] Add unit tests for `colorblind` palette exact RGB/alpha values and non-color cue flags in `internal/palette/palette_test.go`
- [X] T048 [P] [US4] Add table-driven unit tests for `--pages` syntax (`1-5,8`, duplicates/overlaps, `0`, `5-2`, `abc`, empty segments) and partial/empty range filtering in `internal/cli/cli_test.go` and `internal/diff/diff_test.go`
- [X] T049 [US4] Add render tests verifying `--palette colorblind` non-color cues (`SC-005`) and `--show-shifts` dotted boxes for intra-page (`> 4pt`) and cross-page reflowed unchanged blocks in `internal/render/render_test.go`

**Checkpoint**: User Stories 1–4 are all independently functional and tested.

---

## Phase 7: User Story 5 - Portable, Predictable Command-Line Experience & Error Handling (Priority: P5)

**Goal**: Harden full CLI ergonomics, usage help (`-h`/`--help`), defaults (`-o diff.pdf`, `--palette default`), strict exit codes (`0`, `1`, `2`), `stderr` error formatting, identical-document `0 changes found` behavior, corrupt/encrypted/missing PDF handling, and input-file overwrite protection across Linux, macOS, and Windows.

**Independent Test**: Execute compiled `difolio` CLI scenarios covering default output `diff.pdf`, identical PDFs (exit `0`, `0` changes), missing/corrupt/encrypted inputs (exit `1`, no corrupt output file left behind), output matching input path (exit `1`, input untouched), unwritable output path (exit `1`), invalid flags/args (exit `2`, usage on `stderr`), and deterministic repeated runs.

### Implementation for User Story 5

- [X] T050 [US5] Harden POSIX/GNU flag parsing (flags before/after positional args, `-h`/`--help` to `stdout` exiting `0`, exact positional arg count validation, descriptive `stderr` usage errors mapped to exit code `2`) per `contracts/cli-contract.md` in `internal/cli/args.go`
- [X] T051 [US5] Harden runtime error wrapping and exit-code translation (`0` success including identical documents, `1` for missing/corrupt/encrypted PDFs, zero-overlap `--pages`, input-overwrite attempts, or unwritable output paths, `2` for CLI argument errors) in `internal/cli/run.go` and `cmd/difolio/main.go`

### Tests for User Story 5

- [X] T052 [P] [US5] Add comprehensive table-driven CLI contract unit tests covering all flags, defaults, help output, exit codes `0`/`1`/`2`, and `stderr` diagnostics in `internal/cli/cli_test.go`
- [X] T053 [US5] Add end-to-end binary integration tests (identical PDFs, missing/corrupt/encrypted PDFs, input-overwrite protection, pre-existing output preserved on failure, deterministic output on repeated runs, `SC-007`) in `cmd/difolio/main_test.go`

**Checkpoint**: All 5 user stories (`US1`–`US5`) are complete, verified, and conform to `contracts/cli-contract.md`.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Cross-story edge-case hardening, performance verification, documentation, and full cross-platform release-readiness checks.

- [X] T054 [P] Add end-to-end edge-case regression suite covering blank pages, raster-only scanned pages, Portrait-vs.-Landscape and Letter-vs.-A4 spreads, multi-column academic layouts, and running headers/footers in `cmd/difolio/main_test.go`
- [X] T055 [P] Add performance benchmark tests verifying 20-page PDF comparison completes in `< 5s` and 200-page PDF completes cleanly within workstation memory bounds (`SC-009`) in `internal/diff/diff_test.go` and `cmd/difolio/main_test.go`
- [X] T056 [P] Write concise project documentation covering installation, CLI usage, palettes, exit codes, and architecture overview in `README.md`
- [X] T057 Run full verification checklist (`gofmt -l .`, `go vet ./...`, `go test -race ./...`, `CGO_ENABLED=0` cross-builds for Linux/macOS/Windows `amd64`/`arm64`) and execute end-to-end scenarios from `specs/001-semantic-pdf-diff/quickstart.md`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup):** No dependencies — start immediately.
- **Phase 2 (Foundational):** Depends on Phase 1 — **BLOCKS** all user stories (`US1`–`US5`).
- **Phase 3 (`US1`, P1 — MVP):** Depends on Phase 2. Establishes core extraction, layout, text diff, spread rendering, and minimal CLI pipeline.
- **Phase 4 (`US2`, P2):** Depends on Phase 3 (`DiffResult` + `render/writer.go`) for Summary Cover Page generation and internal spread link targets.
- **Phase 5 (`US3`, P3):** Depends on Phase 2 (`extract/reader.go`, `model`) and integrates into Phase 3's `diff/compare.go` and `render/{spread,overlays}.go`.
- **Phase 6 (`US4`, P4):** Depends on Phase 2 (`palette`) and extends Phase 3/4/5 (`cli/args.go`, `diff/compare.go`, `render/overlays.go`).
- **Phase 7 (`US5`, P5):** Depends on Phases 3–6 so all flags and runtime error paths exist for complete CLI contract hardening and binary integration tests.
- **Phase 8 (Polish):** Depends on Phases 3–7.

### Parallel Opportunities

- **Phase 1:** `T002`, `T003`, `T004` run in parallel right after `T001`.
- **Phase 2:** `T006`, `T007`, `T008` run in parallel alongside `T005`; `T011`, `T012` run in parallel once `T005`/`T007` complete.
- **Phase 3 (`US1`):** `T013` (CMap), `T015` (layout order), and `T019` (Form XObject importer) touch independent packages and can run in parallel; tests `T023`, `T024`, `T025` run in parallel.
- **Phase 5 (`US3`):** `T032` (asset extractor), `T033` (page aligner), `T034` (asset diff), and `T035` (gutter connectors) live in separate files and can be implemented in parallel; tests `T040`, `T041` run in parallel.
- **Phase 6 (`US4`):** `T043` (colorblind palette) and `T044` (`--pages` parser) run in parallel; tests `T047`, `T048` run in parallel.
- **Phase 8 (Polish):** `T054`, `T055`, and `T056` run in parallel before final verification `T057`.

---

## Parallel Example: User Story 1 & User Story 3

```bash
# User Story 1 parallel package work (different files, zero overlap):
Task T013: Implement CMap & encoding decoder in internal/extract/cmap.go
Task T015: Implement word/line/column ordering in internal/layout/order.go
Task T019: Implement Form XObject page importer in internal/render/xobject.go

# User Story 3 parallel package work (different files, zero overlap):
Task T032: Implement raster image & vector asset extraction in internal/extract/assets.go
Task T033: Implement Needleman-Wunsch page alignment in internal/diff/align.go
Task T034: Implement per-spread visual asset matching in internal/diff/assets.go
Task T035: Implement same-spread gutter connector anchors in internal/diff/connectors.go
```

---

## Implementation Strategy

### MVP First (Phases 1 → 2 → 3 / User Story 1)
1. Complete **Phase 1 (Setup)** — `go.mod`, dependencies, directory skeleton, and cross-OS GitHub Actions CI.
2. Complete **Phase 2 (Foundational)** — `model`, `palette`, `testpdf`, `extract/reader`, `render/writer`.
3. Complete **Phase 3 (`US1`)** — full side-by-side semantic text diffing with reflow suppression and two-tier macro/micro highlights.
4. **STOP and VALIDATE**: Run `go test -race ./...` and verify a real `difolio old.pdf new.pdf -o out.pdf` run end-to-end.

### Incremental Delivery
1. **MVP (`US1`)**: Side-by-side semantic text diff PDF.
2. **+ `US2`**: Interactive clickable Summary Cover Page & `--no-summary`.
3. **+ `US3`**: Visual asset diffs (`IMG CHANGED`/`ADDED`/`REMOVED`), mid-document orphan page placeholders, and gutter connectors (`--no-connectors`).
4. **+ `US4`**: `--palette colorblind`, `--show-shifts`, and `--pages` filtering.
5. **+ `US5` & Polish**: Complete CLI contract hardening, edge-case regression suite, 20/200-page benchmarks, `README.md`, and cross-OS static binary verification.

---

## Notes

- Every commit during implementation MUST pass `gofmt -l .`, `go vet ./...`, and `go test -race ./...`, follow Conventional Commits, and include `Co-authored-by: Gemini <200291788+gemini-code-assist@users.noreply.github.com>` per `AGENTS.md`.
- Every bugfix discovered during implementation MUST add a red-green regression unit test per Constitution Principle V.
- Keep `cmd/difolio/main.go` thin; all testable business logic belongs under `internal/`.
