---
description: "Implementation tasks for suppressing repagination noise in difolio"
---

# Tasks: Suppress Repagination Noise

**Inputs**: [spec.md](spec.md), [plan.md](plan.md), [research.md](research.md), [data-model.md](data-model.md), [CLI contract](contracts/cli-output.md), [quickstart.md](quickstart.md), [investigation.md](investigation.md).

**Ownership**: US1 implements the comparison and output changes. US2 validates them with independent fixtures; it is not a second implementation pass. No new flags, dependencies or runtime tools.

**Tests**: Follow [Constitution V](../../.specify/memory/constitution.md). For every defect, run a focused regression before the fix, capture the failing assertion, then fix and rerun. Missing tests or compile failures do not count as red. Controls may already pass. Keep each fix and regression together in a green commit.

**Format**: `[P]` marks independent tasks within a batch after prerequisites. Code paths are relative to the repository root. Field citations point to canonical definitions, not a requirement to export new Go types.

## Phase 1: Setup (Shared Infrastructure)

- [X] T001 Confirm Go 1.26 and existing dependencies in `go.mod`; run the baseline in `specs/002-suppress-repagination-noise/quickstart.md` §1. Separate existing failures from new regressions.
- [X] T002 Map `specs/002-suppress-repagination-noise/investigation.md` to the builders in `internal/diff/diff_test.go` and `internal/testpdf/builder.go`. Specify expected changed words, page pairings and unchanged controls for T003–T004 without copying thesis text or depending on local files.

## Phase 2: Foundational (Blocking Prerequisites)

- [X] T003 [P] Create test-only builders in `internal/diff/repagination_fixtures_test.go` for reversible partitions of identical words into lines, blocks, columns and pages. Support repeated passages, long insertions, anchored word coordinates, callouts, notes and running lines. Do not mutate inputs when reversing them.
- [X] T004 [P] Add generated pairs in `internal/testpdf/repagination.go` using `internal/testpdf/builder.go`: clean and edited overflow, independent and mixed structural controls, a five-edit comparison and the mandatory [20→21-page cascade](quickstart.md#combined-pagination-regression). Provide expected source regions independently of the matcher and write only under callers' `t.TempDir()`.

**Checkpoint**: Run `go test ./internal/diff ./internal/testpdf ./internal/render ./cmd/difolio`. Both fixture sets must build without production changes or private files.

## Phase 3: User Story 1 — Distinguish edits from repagination (Priority: P1) — MVP

**Goal**: Implement matching, classification, projection and navigation in one path (FR-001–005; SC-002, SC-004, SC-005).

**Independent test**: A rewrite moves an unchanged paragraph, list and footnote. Only actual edits are marked. Every page remains visible once. An independent section restores the structural label without marking carried words. Exercise both directions.

### Regression and contract tests first

- [X] T005 [P] [US1] Add table-driven `TestCompare_RepaginationText` and `TestCompare_RepaginationRecovery` in `internal/diff/repagination_text_test.go` using [quickstart §2](quickstart.md#matching-and-classification-controls). Cover the 75+2 ↔ 77 and 148 ↔ 83+1+64 splits, columns, lists, note tails, two-page role controls, soft and visible hyphens, punctuation inside reflow, 200/1,000-word offsets including interior recovery, five copies becoming four, three-page splits, merges, redistributed/replaced chapters and disjoint inputs. Assert exact changed boxes and multiplicity, not only completion.
- [X] T006 [P] [US1] Add `TestCompare_RepaginationGaps` in `internal/diff/repagination_gaps_test.go` through existing `Compare` results, not future constants. Test [research §5](research.md#5-when-is-a-one-sided-spread-overflow) both ways: clean continuation, local edit, independent section sharing a page with carried text, consecutive gaps, short tail, duplicate, ambiguous, blank, furniture-only and asset-only gaps. Check page conservation, structural fallback, shift-only totals and a valid unchanged overflow-only selection.
- [X] T007 [P] [US1] Add `TestRenderPDF_Repagination` in `internal/render/repagination_test.go` against `specs/002-suppress-repagination-noise/contracts/cli-output.md`. Decode page resources and streams in both directions. Verify source forms, slot dimensions, white overflow slot, no false hatch, label or connector, true structural labels including mixed pages, clean matched words and no row for movement alone.
- [X] T008 [P] [US1] Add `TestEndToEnd_Repagination` and `TestEndToEnd_RepaginationCascade` in `cmd/difolio/repagination_test.go`. Run the simple rewrite, true orphan controls and [combined fixture](quickstart.md#combined-pagination-regression) both ways through the existing CLI with a fixed clock. Validate the PDF, exact edit regions, unchanged list and note, page conservation, counts, every destination, `--no-summary` and determinism.

**Red gate**: Join T005–T008. Run `go test -count=1 -v -run Repagination ./internal/diff ./internal/render ./cmd/difolio` before T009. Record baseline failures by behavior. Do not defer matcher-defining cases to US2.

### Implementation

- [X] T009 [US1] Build immutable positioned references in `internal/diff/occurrences.go` following [data-model.md](data-model.md#source-occurrence-and-comparison-token): `Occurrence.Side`, `Occurrence.SpreadPos`, `Occurrence.PageNumber`, `Occurrence.Block`, `Occurrence.Column`, `Occurrence.Line`, `Occurrence.Word`, `Word.LineIndex`, `Occurrence.Text`, `Occurrence.Normalized`, `Occurrence.Box`. Preserve existing layout order and guard invalid geometry.
- [X] T010 [US1] Identify body, running slots and linked notes in `internal/diff/flows.go` per [data-model.md](data-model.md#source-occurrence-and-comparison-token) `Occurrence.Role`, `Occurrence.Flow`. Apply research §4 in order, including two-page corroboration, callout precedence and the uncertain-content default. Keep running lines out of body anchors.
- [X] T011 [US1] Build literal tokens and contextual wrap candidates in `internal/diff/occurrences.go` per [data-model.md](data-model.md#source-occurrence-and-comparison-token) `Token.Key`, `Token.Parts`. Apply research §3 for exact lexical compounds, soft breaks, independently corroborated visible hyphens and ambiguous spelling. Preserve source boxes across page breaks.
- [X] T012 [US1] Add budget, tie-breaking and progress tests in `internal/diff/wordmatch_test.go`, then implement bounded matching in `internal/diff/wordmatch.go` per [data-model.md](data-model.md#correspondence-and-content-edit) `Match.Old`, `Match.New`, `Match.Evidence`. Follow research §2: trim ends, verify and extend ordered phrase anchors, search distant longer contexts across residual intervals, reconcile repeated units once, then use bounded local alignment. Guard the 250,000-cell budget including sentinels by division; exercise the 64-token last resort without imposing a displacement limit.
- [X] T013 [US1] Integrate the matcher into `diffTextDocumentWide` in `internal/diff/text.go`. Retain strong block anchors, resolve whole gaps before projection, compare linked notes by callout and running slots literally, and distinguish repeated section headers from edited labels. Limit reorder recovery to unused occurrences. Replace unbounded block pairing and word matrices; retain evidence for T015 and release scratch state per [data-model.md](data-model.md#lifetime-and-transitions).
- [X] T014 [US1] Project residuals once in `internal/diff/text.go` and `internal/diff/projection.go`. Use [data-model.md](data-model.md#correspondence-and-content-edit) `Edit.Old`, `Edit.New`, `Edit.Kind`; [data-model.md](data-model.md#annotation-geometry) `RegionAnnotation.Boxes`, `RegionAnnotation.MarginSpan`, `DeletionAnnotation.LeftBoxes`, `DeletionAnnotation.LeftMarginSpan`, `DeletionAnnotation.HasRightTarget`, `DeletionAnnotation.RightTargetY`, `ModificationAnnotation.LeftMicroDeletions`, `ModificationAnnotation.RightMicroAdditions`, `ModificationAnnotation.LeftMacroBoxes`, `ModificationAnnotation.RightMacroBoxes`, `ModificationAnnotation.LeftMarginSpan`, `ModificationAnnotation.RightMarginSpan`, `ShiftAnnotation.Side`, `ShiftAnnotation.BBox`, `ShiftAnnotation.CrossPage`, `ShiftAnnotation.SourcePageNumber`; [data-model.md](data-model.md#summary-and-navigation) `SpreadDiff.Shifts`, `SpreadDiff.Additions`, `SpreadDiff.Deletions`, `SpreadDiff.Modifications`. Preserve shift thresholds, deletion interpolation, same-line grouping and actual sides of cross-spread edits. Rerun T005 and existing chapter, footer and two-word regressions.
- [X] T015 [US1] Add `SpreadOverflow` in `internal/diff/compare.go` and classify provisional gaps in `internal/diff/overflow.go` per [data-model.md](data-model.md#gap-evidence-and-spread-state) `Gap.Matches`, `Gap.CounterpartRanges`, `Gap.Continuation`, `Gap.IndependentSection`, `SpreadDiff.Kind`, `SpreadDiff.OldPage`, `SpreadDiff.NewPage`. Apply the first applicable rule symmetrically before assets, connectors and filtering. Preserve `internal/diff/align.go` ordering and matched words even on mixed structural pages.
- [X] T016 [P] [US1] Handle one-sided assets by page presence in `internal/diff/assets.go` and check `internal/diff/connectors.go` against [data-model.md](data-model.md#summary-and-navigation) `SpreadDiff.AssetChanges`, `SpreadDiff.Connectors`. Preserve paired asset matching and prevent connectors into missing slots.
- [X] T017 [P] [US1] Finalize structural fallback, summary eligibility and filtered aggregation in `internal/diff/compare.go` per [data-model.md](data-model.md#summary-and-navigation) `SpreadDiff.SpreadIndex`, `SpreadDiff.Summary`, `PageChangeSummary.Kind`, `PageChangeSummary.SpreadIndex`, `PageChangeSummary.OldPageNumber`, `PageChangeSummary.NewPageNumber`, `PageChangeSummary.Additions`, `PageChangeSummary.Deletions`, `PageChangeSummary.Modifications`, `PageChangeSummary.VisualAssetChanges`, `PageChangeSummary.HasChanges`, `Scorecard.Additions`, `Scorecard.Deletions`, `Scorecard.Modifications`, `Scorecard.VisualAssetChanges`. Match before `--pages` and preserve empty-selection errors.
- [X] T018 [P] [US1] Gate placeholders by [data-model.md](data-model.md#gap-evidence-and-spread-state) `SpreadDiff.Kind`, `SpreadDiff.OldPage`, `SpreadDiff.NewPage` in `internal/render/spread.go`. Use [data-model.md](data-model.md#summary-and-navigation) `ChangeIndex.Row`, `ChangeIndex.Link` in `internal/render/summary.go` for present-side labels and filtered destinations. Preserve slot geometry and styling.
- [X] T019 [US1] Run T005–T008, matrix checks, existing `internal/diff/diff_test.go`, `internal/render/render_test.go` and `cmd/difolio/main_test.go` via `go test -count=1 ./internal/diff ./internal/render ./cmd/difolio`. Verify both directions and the required cascade ran and passed; do not weaken structural or precision controls.

**Checkpoint**: US1 works without the thesis or US2. Distinguish an unchanged overflow-only selection from an intentionally blank orphan.

## Phase 4: User Story 2 — Preserve genuine edits while removing false positives (Priority: P2)

**Goal**: Independently verify the precision of genuine changes and navigation (FR-001, FR-003–005; SC-001, SC-003).

**Independent test**: Run a separate five-edit pair. The changed contents reference, comma, body number, note and contents title must be visible without marks on neighboring words. Verify that edited overflow is reachable and movement alone is not indexed.

### Independent regression and contract tests

- [X] T020 [P] [US2] Add `TestCompare_RepaginationEdits` in `internal/diff/repagination_edits_test.go`. Assert all five exact regions from SC-003. Include decimal and case changes, a duplicated list occurrence, edited versus repeated headers, changed folios, an edited note tail, one-sided edits and a cross-spread replacement.
- [X] T021 [P] [US2] Add `TestRenderPDF_RepaginationEdits` in `internal/render/repagination_edits_test.go` against `specs/002-suppress-repagination-noise/contracts/cli-output.md`. Check decoded marks and bars, edited overflow on either side, an asset on overflow, true labels without `p.0`, selected-only totals and destinations after noncontiguous selection and summary pagination.
- [X] T022 [P] [US2] Add `TestEndToEnd_RepaginationEdits` in `cmd/difolio/repagination_edits_test.go`. Exercise the five-edit fixture and the cascade with `--palette colorblind`, `--show-shifts`, `--show-connectors`, `--pages` and `--no-summary` through `internal/cli/run.go` with a fixed clock. Compare to default results for semantic consistency, correct selection and repeatability.

### Validation and conditional fixes

Run T020–T022 first. For T023–T026, record passing checks without changing production code. Only if an assertion fails, isolate it in a failing unit regression, correct the responsible US1 path and rerun that regression plus prior controls. Do not implement parallel matching or rendering logic.

- [X] T023 [US2] Check T020's exact token changes and occurrence counts against `internal/diff/occurrences.go` and `internal/diff/wordmatch.go`, using [data-model.md](data-model.md#source-occurrence-and-comparison-token) `Token.Key`, `Token.Parts`. Verify T005's positive joins still pass.
- [X] T024 [US2] Check T020's folio, contents number, body number and note locations against `internal/diff/flows.go` and `internal/diff/text.go` per [data-model.md](data-model.md#source-occurrence-and-comparison-token) `Occurrence.Role`, `Occurrence.Flow`. Confirm no unrelated body change.
- [X] T025 [US2] Compare T020–T021's projected records in `internal/diff/projection.go` to the actual bars and marks from `internal/render/overlays.go` per [data-model.md](data-model.md#correspondence-and-content-edit) `Edit.Kind`. Verify one-sided and cross-spread cases, with no phantom bars or duplicate same-spread counts.
- [X] T026 [US2] Reconcile T021–T022's full, paginated and subset outputs from `internal/diff/compare.go` and `internal/render/summary.go` per [data-model.md](data-model.md#summary-and-navigation) `PageChangeSummary.HasChanges`, `ChangeIndex.Row`, `ChangeIndex.Link`. Compare edited overflow-only selection against its full-report counterpart.
- [X] T027 [US2] Run the listing and targeted commands in `specs/002-suppress-repagination-noise/quickstart.md` §2. Verify T020–T022 independently and rerun US1. Report edit locations, actual destinations and any conditional fixes in the handoff.

**Checkpoint**: Both rewrite links and all five edits survive. Real displayed folio changes can legitimately add index rows.

## Phase 5: Polish & Cross-Cutting Concerns

- [X] T028 [P] Add `BenchmarkRepagination` in `internal/diff/repagination_benchmark_test.go` for increasing sizes of repetitive, fully rewritten, differently segmented and distantly displaced passages. Run `go test -run '^$' -bench Repagination -benchmem ./internal/diff`. Report allocation trends separately from retained heap and investigate quadratic workspace growth in `internal/diff/wordmatch.go` before sign-off.
- [X] T029 [P] Follow `specs/002-suppress-repagination-noise/quickstart.md` §3 with a freshly built binary and scratch output if the thesis pair is available. Verify old/new 10→10 and 15→16, page 2 references, 32→33 comma, 39→40 folios, clean neighboring prose and the new 11 continuation in both directions. Check page conservation, subsets and links. Report unavailable inputs as an unrun manual check, never a pass or a reason to skip T008.
- [X] T030 Run `specs/002-suppress-repagination-noise/quickstart.md` §4, including formatting, vet, uncached full tests, race tests and the existing 20/200/500-page gates in `cmd/difolio/main_test.go` and `internal/diff/diff_test.go`. Confirm a `CGO_ENABLED=0` build into a temporary directory, unchanged CLI errors and output protection, no new dependencies in `go.mod` and no generated PDFs or binaries in the intended diff.

## Dependencies & Execution Order

```text
T001 → T002 → {T003, T004}
             → US1: {T005–T008} → T009 → T010 → T011 → T012 → T013 → T014 → T015
                    → {T016, T017, T018} → T019 (MVP)
             → US2: {T020–T022} → T023 → T024 → T025 → T026 → T027
             → {T028, T029} → T030
```

Finish both fixture builders before the story tests. US1 stands alone. US2 validates the integrated US1 path with independent assertions. Braces indicate independent file owners; join each batch before shared package testing or production changes. Run timed scale gates separately from benchmarks.

## Parallel Example: User Story 1

After T003–T004, prepare T005 (text and recovery), T006 (gaps), T007 (render contract) and T008 (CLI and cascade) in distinct files. Join for the red gate. After T015, assets/connectors, aggregation and rendering can proceed independently in T016–T018.

## Parallel Example: User Story 2

After T019, prepare T020 (semantic assertions), T021 (PDF streams and links) and T022 (CLI options) against the shared fixtures without concurrently editing the builders. Join before T023; coordinate any regression fixes serially.

## Implementation Strategy

**MVP first:** Complete T001–T019 and validate SC-002, SC-004 and SC-005 in both directions. Run the repository verification gates before any commit or MVP handoff. This checkpoint does not replace local thesis acceptance.

**Incremental delivery:** Complete T020–T027 for independent precision and navigation checks, then T028–T030 for scale, local acceptance and final verification. Record red/green evidence, benchmark results and any skipped local checks. Do not stage private inputs or generated reports.
