# AGENTS.md — `difolio` Engineering & Agent Guidelines

This document defines the engineering, testing, and Git standards for working on **`difolio`**, a Go CLI tool for semantic, layout-aware PDF diffing.

## 1. Project Context & Scope

- **Source of truth:** Read [docs/difolio_project_specification.md](docs/difolio_project_specification.md) before designing or implementing features. It defines the spread layout, diff visualization rules, color palettes, CLI flags, exit codes (`0` success, `1` runtime/I/O error, `2` invalid CLI args), edge cases, and acceptance criteria.
- **Respect non-goals:** Do not introduce a 1-page merged/overlay view, OCR, an interactive GUI/web viewer, or PDF editing/patch merging.
- **Stay scoped:** Make minimal, focused changes aligned with the requested task. Avoid speculative abstractions or unrelated cleanups.

---

## 2. Go Best Practices

### Formatting & Static Analysis
- Always format Go code with `gofmt` (or `goimports`). Never commit unformatted code.
- Run `go vet ./...` on every change and resolve all findings.
- If `golangci-lint` is configured in the repository, ensure it passes cleanly.

### Package & Architecture Design
- Keep `cmd/difolio` thin: parse flags, wire dependencies, handle exit codes, and delegate all business logic to packages under `internal/`.
- Organize packages by domain responsibility (e.g., PDF extraction, layout/reading-order analysis, semantic diffing, PDF rendering), not by generic buckets. Avoid vague package names like `util`, `common`, or `helpers`.
- Keep package APIs small and cohesive; export only what other packages actually need.
- Prefer the Go standard library before adding third-party dependencies. Justify any new dependency in `go.mod`.

### Error Handling
- Always check and handle returned errors—never silently discard them with `_` unless explicitly documented why it is safe.
- Wrap errors with context at package boundaries using `fmt.Errorf("action description: %w", err)` so callers can inspect chains with `errors.Is` and `errors.As`.
- Define sentinel errors (e.g., `var ErrEncryptedPDF = errors.New(...)`) or typed errors for conditions callers or the CLI must distinguish (such as exit code `1` vs `2`).
- Never `panic` for recoverable or runtime errors in library/internal packages. Reserve process exit (`os.Exit`) for `cmd/difolio/main.go`.
- Write error messages in lowercase without trailing punctuation (e.g., `"open input pdf: %w"`).

### Types, Interfaces & Readability
- **Accept interfaces, return concrete structs.** Define small interfaces (often 1–3 methods) in the consuming package, not alongside the implementation.
- Make the zero value of structs useful where practical.
- Favor early returns (guard clauses) to keep the happy path unindented and avoid deep nesting.
- Keep functions focused and readable; extract helpers when a function mixes distinct levels of abstraction.
- Avoid `any` / `interface{}` when concrete types or constrained generics express the contract more clearly.
- Write GoDoc comments on all exported packages, types, functions, and constants, starting with the symbol's name. Comment *why* for non-obvious algorithms (e.g., coordinate transforms, reflow thresholds, multi-column ordering), not *what* obvious code does.

### Resources, Numerical Safety & Determinism
- Acquire resources and `defer` their cleanup immediately after checking the error. For writable files or streams, check the `Close()` error explicitly (e.g., via a named return error) so write/flush failures are never lost.
- Guard all geometry and layout math against edge cases: empty/blank pages, zero-width or zero-height bounding boxes, mismatched page sizes/orientations, and division by zero.
- Keep outputs deterministic: sort map keys before iterating whenever iteration order affects diff output, PDF objects, or logs.

### Concurrency & Context
- Pass `context.Context` as the first parameter (`ctx context.Context`) for operations involving I/O, cancellation, or timeouts. Never store a `context.Context` inside a struct.
- Every goroutine must have a clear termination condition; avoid goroutine leaks.
- Only the sender should close a channel.
- Always test concurrent code with the race detector (`go test -race ./...`).

---

## 3. Testing & Bugfix Policy

### Mandatory Regression Tests for Bugfixes
- **Every bugfix MUST include at least one unit test** that reproduces the bug.
- Follow a red-green workflow for bugfixes:
  1. Write a focused unit test that reproduces the exact failure mode and verify it **fails** before the fix.
  2. Implement the minimal fix for the root cause.
  3. Verify the new test and the full test suite **pass**.
- Name regression tests clearly after the behavior/edge case being protected (e.g., `TestDiffPages_EmptyPageDoesNotDivideByZero`), not just an opaque issue number.

### Go Testing Standards
- Use **table-driven tests** (`[]struct { name string; ... }` with `t.Run(tc.name, ...)`) for functions with multiple inputs, boundary conditions, and error cases.
- Use `t.Helper()` in test helper functions so failure line numbers point to the failing test case.
- Use `t.TempDir()` for temporary files and fixtures—never leave artifacts behind in the working tree.
- Keep unit tests fast, isolated, and deterministic: no network access, no wall-clock flakiness, and no shared mutable global state.
- Test both happy paths and edge cases specified in the project spec (identical PDFs, empty pages, added/deleted pages, portrait vs. landscape spreads, multi-column reading order, reflow suppression, `--palette colorblind`, and CLI exit codes).
- Prefer testing observable behavior through package APIs rather than brittle private implementation details.

---

## 4. Git Commit Best Practices

### Atomic Changes
- **One logical change per commit:** Each commit should accomplish a single, cohesive purpose (e.g., one feature slice, one bugfix + its regression test, or one isolated refactor).
- Do not mix unrelated edits—such as formatting sweeps, dependency bumps, refactors, and behavioral changes—into the same commit.
- Keep the commit history **bisectable**: every commit must build cleanly and pass all tests (`go test ./...`).
- Never commit build binaries, generated diff PDFs, editor swap files, temporary scratch files, or secrets.

### Commit Messages
Follow **Conventional Commits**:

```text
<type>(<scope>): <imperative summary>

<optional body explaining why and key context>

Co-authored-by: Gemini <200291788+gemini-code-assist@users.noreply.github.com>
```

- **Types:** `feat`, `fix`, `refactor`, `test`, `docs`, `perf`, `chore`, `build`, `ci`.
- **Scope (optional):** Short module or subsystem name (e.g., `cli`, `extract`, `diff`, `render`, `layout`).
- **Subject line:**
  - Use the imperative mood ("add", "fix", "suppress", "handle" — not "added", "fixes", or "handling").
  - Keep it concise (aim for ≤ 50 characters, hard limit 72 characters).
  - Do not capitalize the first letter after the colon, and do not end with a period.
- **Body (required for non-trivial changes):**
  - Separate from the subject with a blank line and wrap lines at 72 characters.
  - Explain *why* the change is needed, the root cause (for bugfixes), and any trade-offs or behavioral impacts—do not restate the diff line by line.
  - Reference related specs, tasks, or issues when relevant.

### AI Co-Authorship Attribution
- For every commit authored or assisted by Antigravity / Gemini, append the following Git trailer at the bottom of the commit message (separated from the subject or body by a blank line):

```text
Co-authored-by: Gemini <200291788+gemini-code-assist@users.noreply.github.com>
```

- Use this exact address: `200291788+gemini-code-assist@users.noreply.github.com` maps to Google's official `gemini-code-assist` GitHub `User` account (display name **Gemini**), ensuring GitHub recognizes the co-author and lists it in the repository's **Contributors** sidebar.
- Do **not** guess unverified addresses (e.g., `antigravity@google.com`, `antigravity@users.noreply.github.com`, or `gemini@google.com`), as they will not appear in Contributors or may link to unrelated personal GitHub accounts.

**Examples:**
```text
fix(layout): guard against zero-height bounding boxes on blank pages

Pages without text spans produced a zero-height box that triggered a
division-by-zero panic during spread vertical alignment. Skip alignment
scaling for empty boxes and add a regression unit test.

Co-authored-by: Gemini <200291788+gemini-code-assist@users.noreply.github.com>
```

```text
feat(palette): add colorblind-safe Okabe-Ito palette and margin glyphs

Co-authored-by: Gemini <200291788+gemini-code-assist@users.noreply.github.com>
```

### Safe Git Hygiene
- Inspect `git status` and `git diff --staged` before committing to ensure only intended changes are included.
- Never bypass Git hooks (no `--no-verify`) and never rewrite or force-push shared history unless explicitly instructed.

---

## 5. Verification Checklist Before Completing Work

Before committing or reporting a task complete, verify:
1. `gofmt -l .` produces no output.
2. `go vet ./...` passes with zero issues.
3. `go test -race ./...` passes completely.
4. Any bugfix includes a dedicated regression unit test that failed prior to the fix.
5. `git diff` is minimal, scoped, and ready for atomic commit(s) with the `Co-authored-by` trailer included.
