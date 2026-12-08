# `difolio` — Visual & Architectural Specification

## 1. Project Overview
**`difolio`** (Diff + Folio) is a command-line tool that compares two fixed-layout PDF documents (`old.pdf` and `new.pdf`) and generates a single, self-contained **side-by-side comparison PDF** (`diff.pdf`).

Unlike pixel-based diff tools that flag entire pages when a single line shifts down, `difolio` performs **semantic text and layout-aware diffing**—highlighting genuine additions, deletions, word-level modifications, and visual asset changes while suppressing pure reflow noise and preserving the original layout of both documents.

---

## 2. Explicit Non-Goals (Out of Scope)
To keep scope focused and prevent over-engineering, `difolio` will **not** implement:
* **1-Page Merged/Overlay View:** All comparisons use the 2-page side-by-side spread architecture.
* **OCR / Scanned Document Text Extraction:** Text diffing applies to native PDF text layers; raster-only pages are evaluated as visual assets.
* **Interactive GUI / Web Viewer:** Output is strictly a standard, portable PDF file viewable in any PDF reader.
* **PDF Editing / Patch Merging:** `difolio` is a read-only visual inspection tool.

---

## 3. Document Layout & Canvas Architecture

### 3.1 Side-by-Side Spread Geometry
* **Canvas Size:** Each comparison spread renders onto a double-width landscape sheet (`width = left_page.width + gutter_width + right_page.width`, `height = max(left_page.height, right_page.height)`).
* **Page Placement:** `old.pdf` renders on the **left**; `new.pdf` renders on the **right**, separated by a clean central gutter (`24pt`–`36pt` width) with a subtle vertical center divider line (`0.5pt`, `#D0D7DE`).
* **Page Alignment:** Corresponding pages are paired sequentially. If a page is inserted or deleted entirely, pair the orphan page with a matching-dimension placeholder page featuring a subtle diagonal hatch pattern and centered label (`"PAGE ADDED"` or `"PAGE DELETED"`).

### 3.2 Optional Gutter Connectors (`--show-connectors`)
* Off by default to keep spreads clean. When `--show-connectors` is enabled, draw thin, low-opacity cubic Bézier splines across the inner page margins and central gutter connecting corresponding modified, added, or deleted blocks directly from the right edge of the left-page text to the left edge of the right-page text (ignoring empty page margins).
* Keep connector opacity low (`35%`–`40%`) so they guide the eye without cluttering the page.

### 3.3 Summary Cover Page (Page 0)
Prepend a clean, auto-generated summary cover page (`Page 1` of the output PDF) containing:
* **Header & Metadata:** `difolio` title, input filenames, file sizes, page counts, and generation timestamp.
* **Diff Scorecard:** Total counts of **Additions**, **Deletions**, **Modifications**, and **Visual Asset Changes**.
* **Interactive Change Index:** A table of pages containing changes, with **clickable internal PDF link annotations** jumping directly to each corresponding spread.

### 3.4 Reflow & Whitespace Suppression
* **Ignore Pure Coordinate Shifts:** If a paragraph or block has identical text content to the previous version and only moved vertically/horizontally due to upstream edits, **do not highlight it** as a change.
* **Optional Shift Indicator (`--show-shifts`):** When enabled, draw a faint gray dotted bounding box (`1pt`, `#8C959F` at `30%` opacity) around unchanged blocks whose coordinates shifted beyond a threshold (e.g., `> 4pt`).

---

## 4. Diff Visualization Rules

All highlight fills **must** use **multiply blend mode** (or `20%`–`25%` alpha transparency) so underlying text and vector graphics remain 100% crisp and legible.

### 4.1 Additions (Right Page Only)
* **Text Highlight:** Fill the bounding box of the added words/lines with the **Addition Fill** color.
* **Margin Indicator:** Draw a solid vertical bar (`3pt` width) in the outer right margin using the **Addition Stroke** color, spanning the vertical height of the addition.

### 4.2 Deletions (Left Page)
* **Left Page (Source):** Keep the original deleted text fully visible. Fill its bounding box with the **Deletion Fill** color and draw a crisp horizontal **strikethrough line** (`1pt` width) in the **Deletion Stroke** color through the vertical midpoint of the text.
* **Right Page (Target):** Never reflow the target page or clutter it with horizontal deletion lines (optional gutter connectors can be enabled with `--show-connectors`).
* **Margin Indicator:** Draw a solid vertical bar (`3pt` width) in the outer left margin using the **Deletion Stroke** color.

### 4.3 Modifications / Changed Lines (Word-Level Precision)
Modified lines avoid full-line yellow background fills to keep unchanged words crisp and uncluttered, highlighting only the changed words paired with red/green outer margin bars:
* **Left Page:** Highlight the specific removed/replaced words using **Deletion Fill** + **strikethrough** (`1pt`), paired with a solid `3pt` vertical bar in the outer left margin using **Deletion Stroke**.
* **Right Page:** Highlight the specific replacement words using **Addition Fill** + a subtle bottom underline (`1pt` width) in **Addition Stroke**, paired with a solid `3pt` vertical bar in the outer right margin using **Addition Stroke**.

### 4.4 Non-Text / Visual Asset Diffs (Images, Charts, Vectors)
* Compare embedded raster images (via decoded visual digest and bounding box dimensions) and distinct vector drawing groups.
* If an asset is modified, resized, added, or removed, draw a **dotted bounding box** (`1.5pt` width, `2pt` dot pattern) around the asset in the **Asset Change Stroke** color, paired with a compact corner pill badge (`IMG CHANGED`, `IMG ADDED`, or `IMG REMOVED`).

---

## 5. Color Palettes (`--palette` CLI Flag)

### 5.1 Standard Palette (`--palette default`)
*Classic semantic Green / Red / Purple scheme derived from GitHub Primer diff hues, reinforced with non-color margin glyphs (`+`/`-`) and `2pt` dotted asset outlines (WCAG 1.4.1).*

| Semantic Role | Fill Color | Stroke / Margin / Line Color | Non-Color Cue |
| :--- | :--- | :--- | :--- |
| **Addition** | `#2EA043` (`22%` opacity) | `#1A7F37` (`100%` opacity) | `+` margin glyph (+ bottom underline on modified words) |
| **Deletion** | `#F85149` (`22%` opacity) | `#CF222E` (`100%` opacity) | Strikethrough + `-` margin glyph |
| **Asset Change** | *Transparent* | `#8250DF` (`100%` opacity) | Dotted bounding box (`2pt` dot) |
| **Gutter Connector** | *Transparent* | `#6E7781` (`35%` opacity) | Thin solid spline (`--show-connectors`) |

### 5.2 Color-Blind Safe Palette (`--palette colorblind`)
*Okabe–Ito / Bang Wong Blue / Vermilion-Orange / Reddish-Purple scheme (safe for Deuteranopia, Protanopia, and Tritanopia), reinforced with distinct geometric cues for non-color redundancy.*

* **Primary Sources:**
  * Masataka Okabe & Kei Ito, *"Color Universal Design (CUD) — How to make figures and presentations that are friendly to Colorblind people"* (2002 / 2008).
  * Bang Wong, *"Points of view: Color blindness"*, *Nature Methods* 8, 441 (2011).
  * W3C WCAG 2.1 Success Criterion 1.4.1 (*Use of Color*).

| Semantic Role | Fill Color | Stroke / Margin / Line Color | Redundant Non-Color Cue |
| :--- | :--- | :--- | :--- |
| **Addition** | `#0072B2` (`22%` opacity) | `#004C7A` (`100%` opacity) | Solid underline + `+` margin glyph |
| **Deletion** | `#D55E00` (`22%` opacity) | `#9E4200` (`100%` opacity) | Strikethrough + `-` margin glyph |
| **Asset Change** | *Transparent* | `#CC79A7` (`100%` opacity) | Dotted bounding box (`2pt` dot) |
| **Gutter Connector** | *Transparent* | `#57606A` (`40%` opacity) | Thin solid spline (`--show-connectors`) |

---

## 6. CLI Interface & Exit Codes

```bash
difolio <old.pdf> <new.pdf> -o <diff.pdf> [options]
```

### Arguments & Flags
* `<old.pdf>` — Path to the baseline/original PDF file (required).
* `<new.pdf>` — Path to the updated/target PDF file (required).
* `-o, --output <path>` — Output path for the comparison PDF (default: `diff.pdf`).
* `--palette <default|colorblind>` — Color scheme selection (default: `default`).
* `--no-summary` — Skip generating the Page 0 summary cover page.
* `--show-connectors` — Enable gutter connector splines linking matching blocks across the gutter (off by default).
* `--show-shifts` — Render faint dotted outlines around unchanged blocks that moved position.
* `--pages <range>` — Optional page subset filter (e.g., `1-5,8`).

### Exit Codes
* `0` — Success (comparison completed, regardless of whether diffs were found).
* `1` — General runtime or I/O error (e.g., file not found, corrupt/encrypted PDF).
* `2` — Invalid CLI arguments.

---

## 7. Edge Cases to Handle Gracefully
1. **Different Page Dimensions / Orientations:** If `old.pdf` page $N$ is Portrait and `new.pdf` page $N$ is Landscape (or different paper sizes like Letter vs. A4), scale/align each page cleanly inside its half of the spread without distorting aspect ratio, mapping bounding-box coordinates accurately.
2. **Multi-Column Layouts:** Reading order extraction must respect column boundaries (e.g., two-column academic papers) rather than reading horizontally across the column gap.
3. **Header / Footer Noise:** Repeated running headers/footers (such as page numbers `"Page 1 of 10"` changing to `"Page 1 of 11"`) should be diffed normally unless suppressed, without triggering false diffs across the body text.
4. **Identical Documents:** If `old.pdf` and `new.pdf` have zero differences, still generate the valid side-by-side PDF (and summary page showing `0 changes found`) and exit with `0`.
5. **Empty Pages:** Handle 0-text / blank pages without division-by-zero or empty bounding-box crashes.

---

## 8. Acceptance Criteria (Verification Checklist)
Before considering implementation complete, verify the following:
- [ ] Running `difolio old.pdf new.pdf -o out.pdf` produces a valid, non-corrupt PDF with `page_count == max(pages(old), pages(new)) + 1` (or without `+ 1` when `--no-summary` is passed).
- [ ] Clicking a page entry on the Summary Cover Page navigates directly to that spread in standard PDF viewers.
- [ ] Adding a paragraph on Page 1 shifts subsequent paragraphs down on Page 1 without highlighting the shifted, unchanged paragraphs as modified.
- [ ] Modifying two words inside a 15-word line keeps unchanged words clean while highlighting only the two removed words with Deletion Fill + strikethrough (and left margin bar) and the two replacement words with Addition Fill + underline (and right margin bar).
- [ ] Running with `--palette colorblind` applies the Blue/Vermilion/Gold palette and renders `+`/`-` margin glyphs and dashed/dotted strokes.
- [ ] Replacing an embedded image with a different image of identical dimensions triggers the dashed `IMG CHANGED` bounding box.

---

## 9. Agent Handoff Notes (For Initial Implementation Session)
> **Prompting Tip:** Before writing code, ask the AI agent to propose the concrete tech stack (e.g., Python with `PyMuPDF` / `fitz` + `difflib`, or Rust with `lopdf` / `pdfium-render`), define the internal data structures for extracted text spans/blocks, and outline a phased implementation plan.