# `difolio`

**`difolio`** (Diff + Folio) is a portable, single-binary Go CLI tool that compares two fixed-layout PDF documents (`old.pdf` and `new.pdf`) and generates a self-contained **side-by-side comparison PDF** (`diff.pdf`).

Unlike pixel-based diff tools that flag entire pages when a single line shifts down, `difolio` performs **semantic text and layout-aware diffing**—suppressing pure intra-page and cross-page reflows while preserving original vector page fidelity.

## Features

- **Portable Single Binary:** Pure Go (`CGO_ENABLED=0`), zero external runtime dependencies, runs identically on Linux, macOS, and Windows (`amd64` / `arm64`).
- **Side-by-Side Vector Spreads:** Embeds original pages as crisp PDF Form XObjects across a central gutter (`old.pdf` left, `new.pdf` right) with aspect-preserving alignment for mismatched dimensions/orientations and hatched `"PAGE ADDED"` / `"PAGE DELETED"` placeholders for mid-document or trailing page changes.
- **Document-Wide Reflow Suppression:** Unchanged paragraphs that shift down or flow across page breaks are not flagged as edits (optionally revealed via `--show-shifts`).
- **Word-Level Modifications:** Highlights only the changed words (red + strikethrough on left, green + underline on right) with red/green outer margin bars (`+`/`-` glyphs), leaving unchanged prose clean.
- **Visual Asset Diffs:** Detects replaced, resized, added, or removed embedded raster images (ignoring lossless recompression) and non-trivial vector drawing groups with `2pt` dotted outlines and `IMG CHANGED`, `IMG ADDED`, and `IMG REMOVED` badges.
- **Interactive Summary Cover Page:** Prepends metadata, a 4-category Diff Scorecard, a palette-aware Visual Legend, and clickable internal PDF link annotations jumping directly to every changed spread.
- **Color-Blind Safe Palette:** `--palette colorblind` applies an Okabe–Ito / Bang Wong Blue / Vermilion-Orange / Reddish-Purple scheme with redundant non-color cues (solid underlines, strikethroughs, `+`/`-` margin glyphs, `2pt` dotted asset outlines).

## Installation / Build

Download a pre-built static binary from [GitHub Releases](https://github.com/alberto-cerato/difolio/releases), install via Go, or build from source:

```bash
# Install via Go
go install github.com/alberto-cerato/difolio/cmd/difolio@latest

# Or build a portable static binary from source
CGO_ENABLED=0 go build -o difolio ./cmd/difolio
```

## Usage

```bash
difolio <old.pdf> <new.pdf> [options]
```

### Options

| Flag | Default | Description |
|---|---|---|
| `-o, --output <path>` | `diff.pdf` | Output path for the comparison PDF (atomic overwrite; protects inputs) |
| `--palette <default\|colorblind>` | `default` | Color palette selection |
| `--no-summary` | `false` | Skip generating the Page 1 Summary Cover Page |
| `--show-connectors` | `false` | Enable cubic Bézier gutter connectors (off by default) |
| `--show-shifts` | `false` | Outline unchanged blocks shifted `> 4pt` or across pages |
| `--pages <range>` | *(all)* | 1-based inclusive spread subset filter (e.g. `1-5,8`) |
| `-h, --help` | `false` | Print usage help and exit `0` |
| `-v, --version` | `false` | Print version information and exit `0` |

### Palettes & Design Sources

- **`--palette default` (default):** Classic Green (`#2EA043` / `#1A7F37`), Red (`#F85149` / `#CF222E`), and Purple (`#8250DF`) semantic diff hues derived from GitHub Primer, reinforced with `+`/`-` margin glyphs, strikethroughs/underlines, and `2pt` dotted asset boxes.
- **`--palette colorblind`:** Blue (`#0072B2`), Vermilion (`#D55E00`), and Reddish Purple (`#CC79A7`) with full solid addition underlines, strikethroughs, `+`/`-` margin glyphs, and `2pt` dotted asset boxes—safe for Deuteranopia, Protanopia, Tritanopia, and grayscale printing.
  - **Sources:**
    - Masataka Okabe & Kei Ito, *"Color Universal Design (CUD) — How to make figures and presentations that are friendly to Colorblind people"* (2002 / 2008).
    - Bang Wong, *"Points of view: Color blindness"*, *Nature Methods* 8, 441 (2011).
    - W3C WCAG 2.1 Success Criterion 1.4.1 (*Use of Color*).

### Exit Codes

- `0` — Success (comparison completed, including identical PDFs with `0` changes)
- `1` — Runtime or I/O error (missing, unreadable, corrupt, or encrypted PDF; zero-overlap `--pages`; unwritable or input-matching output path)
- `2` — Invalid CLI arguments

## Development & Verification

```bash
gofmt -l .
go vet ./...
go test -race ./...
```

## License

[MIT](LICENSE)
