# `difolio`

**`difolio`** (Diff + Folio) is a portable, single-binary Go CLI tool that compares two fixed-layout PDF documents (`old.pdf` and `new.pdf`) and generates a self-contained **side-by-side comparison PDF** (`diff.pdf`).

Unlike pixel-based diff tools that flag entire pages when a single line shifts down, `difolio` performs **semantic text and layout-aware diffing**—suppressing pure intra-page and cross-page reflows while preserving original vector page fidelity.

## Features

- **Portable Single Binary:** Pure Go (`CGO_ENABLED=0`), zero external runtime dependencies, runs identically on Linux, macOS, and Windows (`amd64` / `arm64`).
- **Side-by-Side Vector Spreads:** Embeds original pages as crisp PDF Form XObjects across a central gutter (`old.pdf` left, `new.pdf` right) with aspect-preserving alignment for mismatched dimensions/orientations and hatched `"PAGE ADDED"` / `"PAGE DELETED"` placeholders for mid-document or trailing page changes.
- **Document-Wide Reflow Suppression:** Unchanged paragraphs that shift down or flow across page breaks are not flagged as edits (optionally revealed via `--show-shifts`).
- **Two-Tier Word Modifications:** Highlights modified lines at the macro level while calling out exact removed words (strikethrough) and replacement words (underline) at the micro level.
- **Visual Asset Diffs:** Detects replaced, resized, added, or removed embedded raster images (ignoring lossless recompression) and non-trivial vector drawing groups with `IMG CHANGED`, `IMG ADDED`, and `IMG REMOVED` badges.
- **Interactive Summary Cover Page:** Prepends metadata, a 4-category Diff Scorecard, and clickable internal PDF link annotations jumping directly to every changed spread.
- **Color-Blind Safe Palette:** `--palette colorblind` applies an Okabe-Ito Blue / Vermilion-Orange / Gold / Purple scheme with redundant non-color cues (`+`/`-` margin glyphs, solid underlines, strikethroughs, dashed margin bars, dotted asset boxes).

## Installation / Build

```bash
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
