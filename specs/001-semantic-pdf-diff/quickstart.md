# Quickstart Validation Guide: `difolio`

**Feature**: `001-semantic-pdf-diff` | **Date**: 2026-12-07

This guide documents how to build, test, cross-compile, and validate `difolio` end-to-end against [spec.md](spec.md), [cli-contract.md](contracts/cli-contract.md), and [data-model.md](data-model.md).

---

## 1. Prerequisites

- Go toolchain (`go version` matching `go.mod`, e.g., Go 1.25+).
- No external PDF tools or C compilers required (`CGO_ENABLED=0`).

---

## 2. Build & Automated Verification

```bash
# Format, static analysis, and race-checked tests
gofmt -l .
go vet ./...
go test -race ./...

# Build portable single binary for current OS/arch
CGO_ENABLED=0 go build -o difolio ./cmd/difolio

# Cross-compile verification (Linux, macOS, Windows)
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o /tmp/difolio-linux-amd64   ./cmd/difolio
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o /tmp/difolio-darwin-arm64  ./cmd/difolio
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /tmp/difolio-windows-amd64.exe ./cmd/difolio
```

**Expected outcome:** Zero formatting diffs, zero `go vet` warnings, all tests pass with `-race`, and all cross-platform binaries build cleanly with `CGO_ENABLED=0`.

---

## 3. End-to-End Validation Scenarios

### Scenario A — Core Side-by-Side Diff & Reflow Suppression (US1, SC-001, SC-003, SC-004)
```bash
./difolio old.pdf new.pdf -o out.pdf
echo "exit=$?"
```
Verify:
- Exit code is `0`; `out.pdf` opens cleanly in a standard PDF viewer.
- Page count is `aligned_spread_count + 1` (Page 1 is Summary Cover Page).
- Inserting a paragraph near the top of Page 1 highlights only the inserted paragraph; shifted unchanged paragraphs remain unhighlighted.
- Deleting text keeps original text legible on the left with Deletion Fill + strikethrough + left margin bar, and shows a right-page hairline + `▸` caret without reflowing the right page.
- Replacing 2 words inside a 15-word line applies Macro Modification fill + outer margin bars to the whole line, Micro Deletion + strikethrough to the 2 removed words on the left, and Micro Addition + underline to the 2 replacement words on the right.

### Scenario B — Summary Cover Page Navigation & `--no-summary` (US2, SC-002)
```bash
./difolio old.pdf new.pdf -o out-no-summary.pdf --no-summary
```
Verify:
- Clicking any page entry in Page 1's Interactive Change Index in `out.pdf` jumps directly to that spread.
- `out-no-summary.pdf` has exactly `1` fewer page than `out.pdf`.

### Scenario C — Visual Assets, Orphan Pages & Connectors (US3, SC-006)
```bash
./difolio old-assets.pdf new-assets.pdf -o out-assets.pdf
./difolio old-assets.pdf new-assets.pdf -o out-conn.pdf --show-connectors
```
Verify:
- Replacing an embedded image with a different image of identical dimensions renders a dashed bounding box and `IMG CHANGED` badge.
- Added/deleted pages pair with matching-dimension hatched placeholder pages labeled `"PAGE ADDED"` / `"PAGE DELETED"`.
- `out-assets.pdf` omits gutter connectors by default; `out-conn.pdf` renders low-opacity text-edge-to-text-edge gutter connectors.

### Scenario D — Color-Blind Palette, Shifts & Page Subsets (US4, SC-005)
```bash
./difolio old.pdf new.pdf -o out-cb.pdf --palette colorblind --show-shifts --pages 1-2,4
```
Verify:
- Palette uses Blue (`#0072B2`) / Vermilion (`#D55E00`) / Gold (`#F0E442`) / Purple (`#CC79A7`) with `+`/`-` margin glyphs, solid underline, strikethrough, `3pt` dashed modification margin bars, and `2pt` dotted asset boxes.
- Unchanged blocks shifted `> 4pt` (or across pages) show faint gray dotted boxes (`1pt`, `#8C959F`, `30%`).
- Only selected spreads `1`, `2`, and `4` appear (plus summary cover page).

### Scenario E — Error Handling, Defaults & Atomic Protection (US5, SC-007)
```bash
# Default output filename
./difolio old.pdf new.pdf                         # writes diff.pdf, exit 0

# Identical PDFs
./difolio old.pdf old.pdf -o identical.pdf        # 0 changes on summary page, exit 0

# Input overwrite protection
./difolio old.pdf new.pdf -o old.pdf              # stderr error, exit 1, old.pdf untouched

# Missing / corrupt PDF
./difolio missing.pdf new.pdf -o err.pdf          # stderr error, exit 1, no err.pdf created

# Invalid CLI arguments
./difolio old.pdf                                 # stderr usage error, exit 2
./difolio old.pdf new.pdf --palette invalid       # stderr error, exit 2
./difolio old.pdf new.pdf --pages 5-2             # stderr error, exit 2
```
