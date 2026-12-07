# difolio Constitution

## Core Principles

### I. Single-Binary Cross-Platform Portability

`difolio` MUST be implemented in Go and distributed as a single, self-contained executable with
zero external runtime dependencies. Running the tool MUST NOT require pre-installed PDF CLI
utilities, scripting runtimes, or OS-specific dynamic libraries on the target machine.

- All packages MUST build and behave consistently across Linux, macOS, and Windows (`amd64` and
  `arm64`).
- File system paths MUST use `path/filepath`, temporary files MUST use OS-portable helpers, and
  pure-Go dependencies MUST be used so standard `CGO_ENABLED=0` cross-compilation (`GOOS`/`GOARCH`)
  works cleanly.

*Rationale:* A single portable binary eliminates environment-specific setup friction and guarantees
identical behavior across developer workstations and CI runners.

### II. Simple, Intuitive CLI & Deterministic Output

The command-line interface MUST stay simple, intuitive, and self-documenting for everyday use
(`difolio <old.pdf> <new.pdf> -o <diff.pdf> [options]`), with sensible defaults (`-o diff.pdf`,
`--palette default`) so common invocations require minimal flags.

- Usage help, error messages, and diagnostics MUST be clear, concise, and written to `stderr`.
- Process exit codes MUST strictly adhere to the project specification: `0` for success, `1` for
  runtime or I/O errors, and `2` for invalid CLI arguments.
- Output PDFs MUST be deterministic (e.g., sorted map keys wherever iteration order affects output)
  and accessible, including first-class support for `--palette colorblind`.

*Rationale:* A predictable, low-friction CLI makes `difolio` effortless to adopt interactively and
dependable inside automated scripts.

### III. Semantic, Layout-Preserving Diff Fidelity

`difolio` MUST generate 2-page side-by-side comparison spreads that preserve the original layout of
both input documents, suppress pure coordinate reflow by default, and render highlights with
multiply/alpha overlays so underlying text and vector graphics remain 100% legible.

- Explicit non-goals in `docs/difolio_project_specification.md` are binding: `difolio` MUST NOT
  introduce a 1-page merged/overlay view, OCR, an interactive GUI/web viewer, or PDF editing/patch
  merging.
- All layout and geometry calculations MUST safely handle edge cases—including blank pages,
  zero-width or zero-height bounding boxes, mismatched page dimensions/orientations, and
  multi-column reading order—without panics or aspect-ratio distortion.

*Rationale:* Strict adherence to layout-aware side-by-side output prevents scope creep and delivers
high-signal visual diffs instead of pixel-shift noise.

### IV. Clean Go Architecture & Library-First Modularity

`cmd/difolio` MUST remain thin—handling only flag parsing, dependency wiring, and exit-code
translation—while all domain logic MUST reside in small, cohesive, independently testable packages
under `internal/` organized by domain responsibility (such as PDF extraction, layout analysis,
semantic diffing, and rendering).

- Code MUST follow idiomatic Go practices: explicit error handling with `fmt.Errorf("...: %w", err)`
  and sentinel/typed errors, no `panic` for recoverable errors in internal packages, small
  consumer-defined interfaces, explicit `Close()` error handling on writable outputs, and
  `context.Context` as the first parameter for I/O or cancellable operations.
- Standard library packages MUST be preferred before introducing third-party modules; every added
  dependency MUST be justified and compatible with pure-Go cross-platform compilation.

*Rationale:* Domain-driven internal packages keep responsibilities clear, avoid generic utility
dumping grounds, and make the codebase easy to test and evolve.

### V. Mandatory Verification & Regression Testing (NON-NEGOTIABLE)

Every bugfix MUST include at least one regression unit test authored in a red-green workflow (proven
to fail before the fix and pass after the fix).

- Every change MUST pass `gofmt -l .` (empty output), `go vet ./...`, and `go test -race ./...`
  before being committed or reported complete.
- Unit tests MUST be fast, isolated, and deterministic—using table-driven tests (`t.Run`),
  `t.Helper()`, and `t.TempDir()`, with no network dependencies or shared mutable global state—and
  MUST cover specification edge cases alongside happy paths.

*Rationale:* Rigorous automated verification and mandatory regression tests protect layout and diff
accuracy and ensure every commit in Git history remains healthy and bisectable.

## Technical Stack & Platform Constraints

- **Language & Build:** Go, compiled as a single static binary (`CGO_ENABLED=0` default). Any
  exception requiring cgo MUST be approved via a constitutional amendment.
- **Supported Operating Systems & Architectures:** Linux (`amd64`, `arm64`), macOS (`amd64`,
  `arm64`), and Windows (`amd64`, `arm64`).
- **Runtime Dependencies:** None. Invoking external system binaries (e.g., Ghostscript, Poppler,
  MuPDF CLI, Tesseract) at runtime is prohibited.
- **Output Format:** Standard, portable PDF files viewable in any compliant PDF viewer, conforming
  to `docs/difolio_project_specification.md`.

## Development Workflow & Quality Gates

- **Spec-First Alignment:** Features, plans, and tasks MUST conform to
  `docs/difolio_project_specification.md` and this constitution before implementation begins.
- **Verification Gate:** All commits MUST compile cleanly and pass `gofmt -l .`, `go vet ./...`,
  and `go test -race ./...` (plus `golangci-lint` if configured in the repository).
- **Atomic Git Hygiene:** Commits MUST be atomic, bisectable, formatted with Conventional Commits,
  and follow the co-authorship attribution rules in `AGENTS.md`.
- **Operational Guidance:** Day-to-day Go engineering, testing, and Git standards are maintained in
  `AGENTS.md` and MUST remain consistent with this constitution.

## Governance

- **Supremacy:** This constitution supersedes conflicting informal practices across specifications,
  implementation plans, task lists, and pull requests.
- **Amendment Procedure:** Any change to principles, technical constraints, or governance rules MUST
  be made through an explicit constitution update documenting the rationale, semantic version bump,
  and any required follow-up updates to downstream specs or plans.
- **Versioning Policy:** Constitutional versions follow Semantic Versioning (`MAJOR.MINOR.PATCH`):
  - `MAJOR`: Backward-incompatible principle removals or redefinitions.
  - `MINOR`: New principles/sections added or materially expanded mandates.
  - `PATCH`: Clarifications, wording improvements, or typo fixes without semantic change.
- **Compliance Review:** Every `/speckit-plan`, `/speckit-tasks`, and code review MUST verify
  adherence to these principles. Any intentional deviation MUST be explicitly justified in writing
  before implementation.

**Version**: 1.0.0 | **Ratified**: 2026-12-07 | **Last Amended**: 2026-12-07
