# Implementation Plan: Suppress Repagination Noise

**Branch**: `002-suppress-repagination-noise` (Spec Kit identifier; Git checkout `main`) | **Date**: 2026-12-18 | **Spec**: [spec.md](spec.md)

**Input**: [Feature specification](spec.md), [thesis investigation](investigation.md), and [project specification](../../docs/difolio_project_specification.md).

## Summary

Fix the existing comparison rather than asking users to select a mode or page range. Keep page alignment for presentation and exact block matches for speed, but let ordered native words establish continuity across differently segmented passages. Use that evidence to distinguish overflow from an independently inserted or removed page. Preserve genuine changes to punctuation, printed references, running text, numbers, and assets. The two thesis rewrites are required findings, not a limit on the index.

## Technical Context

**Language/Version**: Go 1.26.0 (`go.mod`).

**Primary Dependencies**: Standard library plus existing pdfcpu v0.16.4 for PDF handling and pflag v1.0.10 for arguments. No new dependency or runtime tool.

**Storage**: Read-only local PDFs, transient matching state over analyzed pages, existing atomic PDF output. No persistent index or extra files.

**Testing**: Go `testing`, in-memory document fixtures, generated PDFs via `internal/testpdf`, pdfcpu validation, fixed clocks, and an optional local thesis check.

**Target Platform**: Linux, macOS and Windows on amd64 and arm64; `CGO_ENABLED=0` for distribution. Race tests use a supported host with cgo.

**Project Type**: Standalone CLI; no service or public library API.

**Performance Goals**: Preserve existing checks: typical 20-page end-to-end run under 5 s, synthetic 200-page comparison within 2 s, and 500-page test with post-GC heap at most 64 MiB. Retained heap is not peak workspace; also measure allocations on large unmatched passages.

**Constraints**: Deterministic output for fixed inputs and clock, column-aware reading order, original word geometry, no document-wide quadratic word matrix, no changes to CLI defaults or output styling.

**Scale/Scope**: Native text, page-gap interpretation, spread annotations, counts and navigation. The 59/60-page thesis pair is an acceptance case, not a runtime dependency. Preserve the streaming extraction path and book-scale behavior.

## Constitution Check

[Constitution](../../.specify/memory/constitution.md) v1.0.0. Pre-research gate: **PASS**. No exception required.

| Principle | Design constraint |
| --- | --- |
| I. Portability | Pure Go; no extra binaries, external text extraction or platform-specific paths. |
| II. CLI and determinism | Keep arguments, palettes, error handling and exit codes. Resolve duplicate matches in a stable order. |
| III. Fidelity | Keep both page images, columns and real edits visible. Guard empty boxes and unpaired pages. No OCR, GUI, merged view or patching. |
| IV. Modularity | Keep semantics in `internal/diff`, drawing in `internal/render`, and `cmd/difolio` thin. Reuse existing model data. |
| V. Verification | Require a failing regression before each fix, deterministic fixtures, then targeted and full verification. Never commit local PDFs or generated reports. |

**Post-design gate: PASS.** The [comparison model](data-model.md) uses existing in-memory page data with bounded local alignment and deterministic one-use matching (I, II, IV). The [output contract](contracts/cli-output.md) retains the CLI, both original pages, real changes and source-page links (II, III). The [validation guide](quickstart.md) distinguishes existing checks from required red-green, end-to-end and scale checks (V). No constitutional exceptions or unresolved design decisions. This is design approval, not a claim that the regressions already pass.

## Project Structure

### Documentation (this feature)

```text
specs/002-suppress-repagination-noise/
├── spec.md
├── investigation.md
├── checklists/requirements.md
├── plan.md
├── research.md
├── data-model.md
├── contracts/cli-output.md
└── quickstart.md
```

### Source Code (repository root)

```text
cmd/difolio/main_test.go       generated-PDF integration and scale checks
internal/
├── model/document.go         existing page, block, line and word data
├── layout/                   existing column order and geometry
├── diff/                     matching, spread classification, annotations and totals
├── render/                   missing-side placement, summary labels and links
└── testpdf/                  existing synthetic PDF builder
```

**Structure Decision**: Extend existing domain packages and their adjacent tests. Matching state is private to `internal/diff`; rendering needs only final spread semantics and positioned annotations. No new public interface, command, package or extraction pass.

## Phase 0 — Research decisions

[Research](research.md) resolves the main trade-off: a block is a useful exact match but a poor boundary for deciding which words changed. Use verified ordered phrase matches and bounded local word comparison between reliable anchors. Keep running furniture out of prose matching, but compare its actual text separately. Treat missing page counterparts as placement decisions until text evidence is available.

## Phase 1 — Integration design

1. **Establish failing cases first.** Reproduce the two block splits from the thesis, a moved note and list, a genuine punctuation edit inside reflow, and a false structural insertion in small independent fixtures. Before production changes, add reverse comparisons, true and mixed insertion/deletion controls, long displacements and the generated 20→21-page cascade. Establish the matching rules in US1; US2 validates the integrated output and changes production code only for a demonstrated regression. Follow the [validation guide](quickstart.md) for each affected layer.
2. **Preserve layout and compare by occurrence (FR-001, FR-003, FR-004).** In `internal/diff/text.go` and private helpers, derive body, note and running-text sequences from existing lines. Keep strong exact anchors. In their gaps, match across blocks and pages before residual pairing. Match short fragments by context; preserve original word boxes, case, punctuation and duplicates. Search the entire unresolved interval for reliable distant matches before using [bounded local comparison](research.md#2-how-can-word-alignment-stay-bounded-and-deterministic). A local search limit is not proof of an edit. Enforce the workspace budget in same-spread reorder recovery too. Use the evidence rules in research §§3–4 for visible hyphens, running lines and linked notes. Do not retain the old unbounded block-pair search as a second document-wide pass.
3. **Project edits once (FR-001, FR-005).** Produce existing word-level marks, shift records and deletion anchors from final correspondences, grouped by source spread and side. Preserve same-line modification grouping and prevent phantom bars, connectors or modifications when normalized passages are identical. Keep changed folios local to their paired spread; do not treat shifted body text as deleted or added.
4. **Resolve page gaps (FR-002).** Leave `alignPages` and its spread order intact. Have document-wide matching return the continuation evidence defined in [data-model.md](data-model.md). In `Compare`, resolve provisional gaps symmetrically before assets, connectors and `--pages`. Apply the [ordered classification rules](data-model.md#gap-evidence-and-spread-state). Independent sections take precedence over continuation; local edits within verified continuation keep `SpreadOverflow`. Ambiguous gaps remain structural. Never discard word matches because a page is structural. Handle one-sided assets by page presence in `assets.go`; keep `connectors.go` paired-only.
5. **Keep output consistent (FR-002, FR-005).** Restrict `HasChanges` and empty structural fallback to the rules in the model. In `internal/render/spread.go` draw a placeholder only for a true orphan. In `summary.go` name the present page on a changed overflow row and keep filtered link destinations. Retain the existing overlay styling and summary pagination. Test that structural status, marks, totals, row labels and destinations agree.

### Acceptance and risks

- **SC-001:** Inspect the local thesis pair using the unchanged invocation. Both rewrite links, the contents updates, the comma and genuine footer changes must survive. No false structural label or unchanged-text highlight. A large index alone is not evidence of failure.
- **SC-002:** Synthetic split, merge, column, note, repeated passage and consecutive gap cases must conserve pages and suppress only movement. Use duplicate, blank and asset-only page controls to prevent overmatching.
- **SC-003:** Check all five deliberately changed regions independently, including punctuation and numbers. Confirm an unchanged overflow-only selection reports zero and an edited overflow selection reports its real changes.
- **SC-004:** Require the [combined synthetic comparison](quickstart.md#combined-pagination-regression) in both directions even without the local PDFs. Verify both rewrites, contents references, the comma, running numbers, page order, clean moved material, totals and destinations against expected source regions.
- **SC-005:** Exercise 200- and 1,000-word displacements, repeated passages, three-page splits, merges, whole-chapter reflow and replacement, and disjoint inputs. Assert recovery and exact changed regions, not merely completion. Test the matrix boundary and benchmark repetitive inputs separately from correctness checks.

Planning stops here. Task breakdown and implementation are subsequent phases.
