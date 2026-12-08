# CLI & Output Contract: `difolio`

**Feature**: `001-semantic-pdf-diff` | **Date**: 2026-12-07

This contract defines the external command-line interface, exit codes, error semantics, and output PDF guarantees for `difolio`.

---

## 1. Command Synopsis

```text
difolio <old.pdf> <new.pdf> [options]
```

Flags MAY appear before or after positional arguments (POSIX/GNU argument ordering).

### Positional Arguments
| Position | Name | Required | Description |
|---|---|---|---|
| 1 | `<old.pdf>` | Yes | Path to the baseline/original PDF file (rendered on the left). |
| 2 | `<new.pdf>` | Yes | Path to the updated/target PDF file (rendered on the right). |

Providing fewer than 2 or more than 2 positional arguments MUST print a clear usage error to `stderr` and exit with code `2`.

### Flags
| Short | Long | Type | Default | Description |
|---|---|---|---|---|
| `-o` | `--output` | `string` | `diff.pdf` | Destination path for the generated side-by-side comparison PDF. |
| | `--palette` | `string` | `default` | Color palette: `default` or `colorblind`. Any other value exits with code `2`. |
| | `--no-summary` | `bool` | `false` | Omit the Page 1 Summary Cover Page. |
| | `--show-connectors` | `bool` | `false` | Draw gutter connector splines linking matching blocks across inner margins and gutter (off by default). |
| | `--show-shifts` | `bool` | `false` | Draw faint gray dotted outlines (`1pt`, `#8C959F`, `30%` opacity) around unchanged blocks shifted `> 4pt` or across pages. |
| | `--pages` | `string` | *(all)* | 1-based inclusive page/spread subset filter (e.g., `1-5,8`). |
| `-h` | `--help` | `bool` | `false` | Print usage help to `stdout` and exit with code `0`. |
| `-v` | `--version` | `bool` | `false` | Print version information to `stdout` and exit with code `0`. |

---

## 2. `--pages` Grammar & Validation Contract

```ebnf
page_spec := item ( "," item )*
item      := page_num | page_num "-" page_num
page_num  := [1-9][0-9]*
```

- Whitespace around commas is rejected or trimmed consistently; empty segments (e.g., `""`, `"1,,2"`, `"1-"`, `"-3"`), `0`, negative numbers, non-numeric tokens, or reversed ranges (`start > end`, e.g. `"5-2"`) MUST exit with code `2`.
- Overlapping ranges and duplicate numbers (e.g., `"1-3,2,3-4"`) are deduplicated and emitted in ascending spread order (`1, 2, 3, 4`).
- If syntactically valid ranges partially exceed the aligned spread count, all overlapping valid spreads are included.
- If a syntactically valid range selects **zero** spreads (e.g., `--pages 50-60` on a 3-spread comparison), `difolio` MUST print an actionable error to `stderr` and exit with code `1`.

---

## 3. Exit Codes & Stream Semantics

| Exit Code | Meaning | Stream Behavior |
|---|---|---|
| `0` | Success (comparison completed, including identical PDFs with `0` changes, or `--help`) | No error output on `stderr`; output PDF written atomically to `--output`. |
| `1` | Runtime or I/O error: missing/unreadable input PDF, corrupt or encrypted PDF, `--pages` selects zero existing spreads, output path resolves to either input file, or output path cannot be written/renamed | Clear, lowercase-prefixed human-readable error message written to `stderr`; any pre-existing file at `--output` remains untouched. |
| `2` | Invalid CLI arguments: wrong positional argument count, unknown flag, invalid `--palette`, malformed `--pages` | Specific error message + concise usage hint written to `stderr`. |

---

## 4. File Safety & Atomic Write Contract

1. **Input Protection:** Before writing, `difolio` resolves `old.pdf`, `new.pdf`, and `--output`. If `--output` resolves to the same file as `old.pdf` or `new.pdf`, `difolio` MUST abort immediately with exit code `1` without modifying either input.
2. **Atomic Overwrite:** Output is written to a temporary file in the destination directory, flushed/closed with explicit error checks, and atomically renamed over `--output`. If any error occurs prior to rename, the temporary file is removed and any pre-existing `--output` file remains intact.

---

## 5. Output PDF Visual & Structural Contract

### Page Count
- Default: `aligned_spread_count + 1` (Page 1 is Summary Cover Page; Pages `2..N+1` are comparison spreads).
- With `--no-summary`: `aligned_spread_count`.
- With `--pages`: `selected_spread_count + (0 if --no-summary else 1)`.

### Summary Cover Page (Page 1, unless `--no-summary`)
- Header & metadata: `difolio` title, `<old.pdf>` & `<new.pdf>` filenames, file sizes, page counts, generation timestamp.
- Diff Scorecard: total counts for **Additions**, **Deletions**, **Modifications**, and **Visual Asset Changes** (`0` across all categories for identical PDFs).
- Interactive Change Index: rows for each spread with ≥ 1 change; every row contains a PDF `/Subtype /Link` annotation with `/Dest [spreadPageRef /Fit]` navigating directly to that spread.

### Comparison Spreads
- Canvas width = `left_width + gutter_width + right_width` (`gutter_width = 30pt` default, within `24pt`–`36pt`), height = `max(left_height, right_height)`.
- Center divider line: `0.5pt`, `#D0D7DE`.
- Source pages embedded natively as Form XObjects (preserving crisp vector text and graphics); aspect ratio strictly preserved when left/right dimensions or orientations differ.
- Orphan pages paired with matching-dimension diagonally hatched placeholder pages labeled `"PAGE ADDED"` or `"PAGE DELETED"`.
- Highlight fills use multiply blend mode (`/BM /Multiply`) + palette alpha so underlying text stays 100% legible.

### Palette Specifications
| Role | `--palette default` (Fill / Stroke / Cue) | `--palette colorblind` (Fill / Stroke / Redundant Cue) |
|---|---|---|
| Addition | `#2EA043` 22% / `#1A7F37` 100% / `+` margin glyph | `#0072B2` 22% / `#004C7A` 100% / solid underline + `+` margin glyph |
| Deletion | `#F85149` 22% / `#CF222E` 100% / strikethrough + `-` margin glyph | `#D55E00` 22% / `#9E4200` 100% / strikethrough + `-` margin glyph |
| Modification (Word-Level) | Left: Deletion Fill + strikethrough + `-` bar; Right: Addition Fill + underline + `+` bar | Left: Vermilion Deletion + `-` bar; Right: Blue Addition + underline + `+` bar |
| Asset Change | Transparent / `#8250DF` 100% / dotted bounding box (`2pt` dot) | Transparent / `#CC79A7` 100% / dotted bounding box (`2pt` dot) |
| Gutter Connector | Transparent / `#6E7781` 35% (text-edge to text-edge via `--show-connectors`) | Transparent / `#57606A` 40% / thin solid spline (via `--show-connectors`) |
| Shift (`--show-shifts`) | Transparent / `#8C959F` 30% (`1pt` dotted) | Transparent / `#8C959F` 30% (`1pt` dotted) |
