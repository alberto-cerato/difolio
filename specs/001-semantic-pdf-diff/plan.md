# Implementation Plan: Semantic Layout-Aware PDF Diff (`difolio`)

**Branch**: `001-semantic-pdf-diff` | **Date**: 2026-12-07 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/001-semantic-pdf-diff/spec.md`

## Summary

`difolio` is a cross-platform, single-binary pure-Go CLI tool that compares two fixed-layout PDF documents (`old.pdf` and `new.pdf`) and generates a self-contained side-by-side comparison PDF (`diff.pdf`). Using `github.com/pdfcpu/pdfcpu` (Apache 2.0, `CGO_ENABLED=0`) as the underlying PDF container parser and writer alongside focused internal Go packages, `difolio` extracts positioned native text and visual assets (`internal/extract`), reconstructs column-aware reading order and semantic text blocks (`internal/layout`), performs content-aware page alignment, document-wide reflow-suppressing text diffing, and visual-aware asset diffing (`internal/diff`), and composes vector-crisp Form XObject spreads with ExtGState multiply/alpha overlays, colorblind-safe cues, gutter connectors, and an interactive clickable Summary Cover Page (`internal/render`), written atomically to disk.

## Technical Context

**Language/Version**: Go 1.25 (`CGO_ENABLED=0` default, single static executable)

**Primary Dependencies**:
- `github.com/pdfcpu/pdfcpu` (Apache 2.0, pure Go): ISO-32000 PDF container parsing, stream decoding, encryption detection, XRef/Form XObject manipulation, and PDF writing/validation.
- `github.com/spf13/pflag` (BSD-3-Clause, pure Go, zero transitive deps): POSIX/GNU CLI flag parsing supporting `-o`/`--output` aliases and flags placed after positional arguments.
- Go standard library (`crypto/sha256`, `image/jpeg`, `image/png`, `path/filepath`, `os`, `context`, `sort`, `testing`, etc.).

**Storage**: Local filesystem only (read-only input PDFs; atomic temp-file + rename output PDF).

**Testing**: Go `testing` package (`go test -race ./...`), table-driven unit tests, pure-Go synthetic PDF fixture builder (`internal/testpdf`) using `t.TempDir()`, and `pdfcpu` structural validation of generated PDFs.

**Target Platform**: Cross-platform single binary — Linux (`amd64`, `arm64`), macOS (`amd64`, `arm64`), and Windows (`amd64`, `arm64`).

**Project Type**: CLI application with cohesive internal domain packages (`cmd/difolio` + `internal/*`).

**Performance Goals**: Complete typical 20-page PDF comparisons in `< 5 seconds` (`SC-009`), first-time end-to-end command run well under `30 seconds` (`SC-008`), `< 15 ms` CLI startup.

**Constraints**: Zero external runtime dependencies (no Ghostscript, Poppler, MuPDF, or Tesseract); `CGO_ENABLED=0`; deterministic PDF output; strict exit codes (`0` success, `1` runtime/I/O error, `2` invalid CLI args); atomic output overwrite protecting input files (`FR-019`); explicit non-goals strictly excluded (`FR-021`).

**Scale/Scope**: Standard workstation documents up to ~200 pages (`SC-009`); 500+ page book-scale bounded-memory streaming tracked as a future post-v1 enhancement.

## Constitution Check

*GATE: Evaluated before Phase 0 research and re-checked after Phase 1 design against [constitution.md](../../.specify/memory/constitution.md).*

| Gate | Requirement | Pre-Research | Post-Design | Verification Notes |
|---|---|---|---|---|
| **Principle I** | Single-binary pure Go (`CGO_ENABLED=0`), zero external runtime deps, Linux/macOS/Windows (`amd64`/`arm64`) | PASS | PASS | Only pure-Go dependencies (`pdfcpu`, `pflag`, stdlib); `path/filepath` + portable atomic rename; zero external CLI calls. |
| **Principle II** | Simple, intuitive CLI (`-o diff.pdf`, `--palette default`), `stderr` errors, exit codes `0`/`1`/`2`, deterministic output | PASS | PASS | Formalized in [cli-contract.md](contracts/cli-contract.md); sorted map keys & injectable clock guarantee deterministic PDFs. |
| **Principle III** | 2-page side-by-side spreads, reflow suppression, multiply/alpha overlays, non-goals respected, safe geometry math | PASS | PASS | Vector Form XObjects + `/BM /Multiply` ExtGState; `Rect` guards empty/zero-area boxes; no 1-page overlay, OCR, GUI, or editing. |
| **Principle IV** | Thin `cmd/difolio`, domain-focused `internal/` packages, idiomatic Go errors/interfaces/context, justified deps | PASS | PASS | Thin `cmd/difolio/main.go` delegates to `internal/{cli,model,palette,extract,layout,diff,render}`; both external deps justified in [research.md](research.md). |
| **Principle V** | Mandatory red-green regression unit tests for bugfixes, `gofmt`, `go vet`, `go test -race ./...`, isolated deterministic tests | PASS | PASS | Pure-Go `internal/testpdf` fixture generator enables fast, deterministic, `t.TempDir()`-isolated table-driven & race-tested suites. |
| **Tech & Workflow Gates** | No cgo, std PDF output, spec-first alignment, atomic commits with `Co-authored-by` | PASS | PASS | All Phase 0/1 artifacts align with `spec.md`, `constitution.md`, and `AGENTS.md`. |

**Gate Verdict:** All constitutional gates **PASS** with zero violations.

## Project Structure

### Documentation (this feature)

```text
specs/001-semantic-pdf-diff/
├── plan.md              # This file (/speckit-plan command output)
├── research.md          # Phase 0 output (/speckit-plan command)
├── data-model.md        # Phase 1 output (/speckit-plan command)
├── quickstart.md        # Phase 1 output (/speckit-plan command)
├── contracts/
│   └── cli-contract.md  # Phase 1 CLI & output PDF contract
├── checklists/
│   └── requirements.md  # Spec quality checklist
└── tasks.md             # Phase 2 output (/speckit-tasks command - NOT created by /speckit-plan)
```

### Source Code (repository root)

```text
.github/
└── workflows/
    └── ci.yml               # Cross-OS CI: gofmt, go vet, go test -race, CGO_ENABLED=0 cross-build
go.mod
go.sum
cmd/
└── difolio/
    ├── main.go              # Thin entrypoint: os.Exit mapping from internal/cli
    └── main_test.go         # End-to-end CLI exit-code & binary integration tests
internal/
├── cli/
│   ├── args.go              # pflag parsing, --pages grammar parser, Config validation (exit 2)
│   ├── run.go               # Orchestrates extract -> layout -> diff -> render pipeline (exit 0/1)
│   └── cli_test.go
├── model/
│   ├── geometry.go          # Rect, Point, PageTransform with zero-area/empty safety guards
│   ├── document.go          # Document, Page, TextSpan, Word, TextLine, TextBlock, VisualAsset
│   └── geometry_test.go
├── palette/
│   ├── palette.go           # Standard & Okabe-Ito colorblind palettes + non-color cue definitions
│   └── palette_test.go
├── extract/
│   ├── reader.go            # pdfcpu opener, encryption/corruption sentinel errors, page metadata
│   ├── cmap.go              # /ToUnicode CMap + standard PDF encoding decoder
│   ├── stream.go            # PDF content-stream interpreter (text runs, Form XObject recursion)
│   ├── assets.go            # Raster image decoder/hasher + non-trivial vector path clustering
│   └── extract_test.go
├── layout/
│   ├── order.go             # Word grouping, line clustering, XY-Cut multi-column reading order
│   ├── blocks.go            # Paragraph/TextBlock grouping + normalized hashing
│   └── layout_test.go
├── diff/
│   ├── align.go             # Weighted Needleman-Wunsch content-aware page alignment
│   ├── text.go              # Document-wide block LCS, reflow/shift detection, macro/micro word diff
│   ├── assets.go            # Per-spread visual asset matching (IMG CHANGED/ADDED/REMOVED)
│   ├── connectors.go        # Same-spread gutter connector anchor & right-page deletion caret math
│   ├── compare.go           # Top-level Compare orchestrator, Scorecard, --pages spread filtering
│   └── diff_test.go
├── render/
│   ├── xobject.go           # Import source pages as isolated Form XObjects + deep resource cloning
│   ├── spread.go            # Double-width spread canvas, mixed-size scaling, gutter divider, placeholders
│   ├── overlays.go          # ExtGState multiply fills, strikethroughs, underlines, margin bars, glyphs, badges, splines
│   ├── summary.go           # Summary Cover Page (metadata, Scorecard, clickable /Subtype /Link index)
│   ├── writer.go            # Deterministic PDF serialization, input-overwrite guard, atomic temp-file rename
│   └── render_test.go
└── testpdf/
    └── builder.go           # Pure-Go deterministic PDF fixture builder for unit & integration tests
```

**Structure Decision**: Standard single-binary Go repository layout (`cmd/difolio/` + domain-separated `internal/` packages). Each package owns one cohesive stage of the pipeline (`cli`, `model`, `palette`, `extract`, `layout`, `diff`, `render`) with small consumer-defined interfaces and zero generic `util`/`common`/`helpers` buckets, directly honoring Constitution Principle IV and `AGENTS.md`.

## Complexity Tracking

No Constitution Check violations require justification.
