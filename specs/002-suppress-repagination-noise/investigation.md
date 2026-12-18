# Investigation: thesis comparison

## Reproduction

Run against the two local inputs, writing to a fresh path to keep the original `diff.pdf` intact:

```sh
./difolio cerato-cacip-tesi-v0.4.pdf cerato-cacip-tesi-v0.5.pdf -o /path/to/scratch/diff.pdf
```

The local binary (`v0.2.1-0.20261208151457-f8c11b8950c1+dirty`) reproduced the supplied report: **52 changed spreads**, with **66 additions, 72 deletions, 17 modifications, and zero visual asset changes**. The report contains 60 comparison spreads and two summary pages. The original and revised PDFs have 59 and 60 pages, respectively. All input page references below are 1-based; they are not output PDF page ordinals.

## What the sources and report show

| Location | Observed difference |
| --- | --- |
| Old 10 → new 10 | The lower-page paragraph on media sanitization is genuinely expanded. The preceding text is unchanged, yet the report marks `ripetibili [5].` near the top. |
| Old 10–11 → new 11–12 | Existing text flows forward. The paragraph following the rewrite and its footnote move from old 10 to new 11. The same six-step list starts on old 11 and appears lower on new 11. The report labels new 11 `PAGE ADDED`. |
| Old 15 → new 16 | The explanation of verification versus validation is genuinely rewritten. This is the second substantive change. |
| Old 2 → new 2 | Some table-of-contents page references really changed. For example, the same chapter title and link target section move from page 25 to 26. |
| Old 32 → new 33 | The report correctly detects `Parallelamente` → `Parallelamente,`. This is a real punctuation edit, not a false positive. |
| Old 39 → new 40, among others | The report has a deletion and addition on this spread; the only visible fills are over the old and new page numbers at the foot of the pages. |

## Why it happens

- **Text equivalence depends on block boundaries.** A temporary diagnostic against the current source showed that the unchanged opening passage of page 10 is represented as blocks of 75 and 2 words in v0.4 but as one 77-word block in v0.5. On page 11 the same 148-word list becomes blocks of 83, 1, and 64 words. [`internal/diff/text.go`](../../internal/diff/text.go) anchors identical block hashes, pairs similar unmatched blocks one-to-one, and then compares words within the chosen pairs. Words outside those pairs can be reported as additions or deletions even when the displayed text is identical.
- **Short moved text cannot be paired across spreads.** The current matcher requires at least five words for cross-spread matching. The moved footnote has a separate two-word final block; the superscript marker and the last word of the introductory passage are separate short blocks as well. The long-text match therefore cannot suppress every part of the moved passage.
- **Page alignment decides structure before text matching.** [`internal/diff/align.go`](../../internal/diff/align.go) chooses one-to-one page pairs and gaps from page similarity. The current comparison treats the gap at new page 11 as a structural insertion even though the page is filled with carried-over text. Footer numbers enter the same text stream and become unmatched when differently numbered pages are paired. [`internal/diff/compare.go`](../../internal/diff/compare.go) counts the resulting change records and structural placeholders, which puts them on the index.

## Required changes to plan

1. Match unchanged text across split and merged regions, including page breaks, short continuations, lists, and footnotes. Keep source geometry so actual edits are still marked on the correct version and page. Do not mask this with a page filter or a looser one-to-one similarity threshold.
2. Use evidence of text continuation to distinguish pagination gaps from independent page insertions and removals. Separate running headers and footers from body matching so they neither anchor nor fragment body edits.
3. Keep actual navigation text and punctuation differences visible. For this pair, the expected report includes the two rewrites as well as genuine contents-page updates and the comma edit. Highlights, totals, and the change index should agree.
4. Add minimal reproducible fixtures for split/merged unchanged text, overflow versus true page insertion/removal, and preservation of genuine small edits. Verify the full thesis report locally as an acceptance check without adding the source PDFs or generated report to Git.
