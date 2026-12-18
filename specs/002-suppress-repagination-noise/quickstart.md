# Validate repagination handling

Run from the repository root with Go 1.26, the module dependencies available, and a C compiler for race testing. These are development tools, not runtime requirements. Use a standard PDF reader for manual inspection. The [CLI contract](contracts/cli-output.md) defines observable behavior; the [data model](data-model.md) defines occurrence and count invariants.

## 1. Establish the baseline

```sh
go version
go test -count=1 ./internal/diff ./internal/render ./cmd/difolio
```

Existing tests should pass even before the fix. They are **not** evidence that the new cases pass. For each bug, first add a focused regression reproducing it and run that test against the old logic. Record the failing assertion, implement the correction, and rerun it plus the suite. No tests or implementation are supplied by this planning phase.

## 2. Verify controlled cases without thesis files

Use `internal/testpdf` and `t.TempDir()` for generated PDFs and in-memory documents for precise word geometry. The following test families are planned names. Once added, check the listing first: a missing family or `[no tests to run]` is not a pass.

```sh
go test -list Repagination ./internal/diff ./internal/render ./cmd/difolio
go test -count=1 -v -run Repagination ./internal/diff ./internal/render ./cmd/difolio
```

| Planned test family | Setup and expected result |
| --- | --- |
| `TestCompare_RepaginationText` | Compare 75 + 2 versus 77 identical words and 148 versus 83 + 1 + 64, then reverse. Rewrap a two-column passage and move a numbered list and note across page breaks. Expect zero edit records for identical content, including short tails. Change one word and require only the corresponding boxes. |
| `TestCompare_RepaginationEdits` | Change a contents reference, comma, body number, note and contents title in separate regions. All five are visible; unchanged neighbors are clean. Contrast a discretionary split with a lexical hyphen, a decimal separator edit, a duplicated list item, and changed versus repeated headers and folios. |
| `TestCompare_RepaginationGaps` | Split an existing passage over one and multiple additional pages; compare both directions, including a short trailing fragment. Expect each source page exactly once and no structural change for overflow. Repeat with an independent section, copied page, intentional blank and asset-only insertion/removal: each genuine orphan retains its structural status. |
| `TestRenderPDF_Repagination` | Inspect decoded spread content and link destinations, not just file size. Unedited overflow has one real page form, a blank opposite slot, no structural label, count or index entry. A local edit or new asset on overflow remains visible and indexed without a fictitious page number. Check both directions, summary pagination and a noncontiguous subset. |
| `TestEndToEnd_Repagination` | Generate a rewrite that pushes a paragraph, list and footnote forward. Compare with the normal CLI path. Assert valid output, unchanged page order, accurate scorecard, links and no false marks. Reverse, then contrast a real structural insertion. Repeat with fixed time for determinism. |

### Matching and classification controls

Run these required cases as part of the `Repagination` families above, in both directions. Compare source locations and changed words, not only totals.

| Fixture | Expected result |
| --- | --- |
| `TestCompare_RepaginationRecovery`: insert 200 and 1,000 distinct words before a repeated passage, changing its block boundaries | Only the insertion is marked; only its removal is marked in reverse. |
| Repeat with a different edit after the passage so prefix/suffix trimming alone cannot solve it. Use a passage longer than 500 tokens, repeated short phrases and a distinguishing longer sequence more than 64 tokens away. | Recover the interior passage across the displacement. Both real edits survive. Exercise the oversized path without an exact block anchor. |
| One paragraph split across three pages, three prose blocks merged, and a whole chapter redistributed | No content edits. Compare the same chapter fully replaced between unchanged neighbors, then two disjoint documents. Report the replacement, recover the following text and never invent a shared passage. |
| Five identical paragraphs become four | Exactly one copy is removed; repeated runs give the same result. |
| Same continuing passage with (a) a word replaced between matched fragments and (b) a separate new heading and new body appended | (a) Edited overflow; (b) structural page. The carried text stays clean in both. See [research §5](research.md#5-when-is-a-one-sided-spread-overflow). |
| Line-end soft hyphen, corroborated and ambiguous visible wraps, intact compounds, two-page running labels and linked notes | Use the positive and negative cases in [research §§3–4](research.md#3-what-counts-as-the-same-word). Include a numeric table cell, a missing running line and an inconsistent margin. Verify the edited note and changed folios do not contaminate the body. |

### Combined pagination regression

`TestEndToEnd_RepaginationCascade` is required in the automated suite, independent of the local thesis. Generate both PDFs in `t.TempDir()` with original synthetic text. Record expected page numbers, changed word regions and clean controls while constructing the fixture, not from the comparison output.

- Create 20 old pages and 21 new pages. Put a contents list on page 2. Expand a paragraph near the bottom of page 5 so its unchanged successor, callout and linked note move to new 6 along with the first portion of old 6's numbered list. Continue that list on new 7. Give the rest of old 6 and later pages enough distinct, stable prose to establish their shifted pairings.
- Place a second rewrite on old 10 → new 11 and an isolated comma edit on old 15 → new 16. Update printed contents references to shifted sections and sequential running page numbers. Keep the remaining chapter wording unchanged. Do not insert an independent section.
- Compare in both directions with the normal CLI path. Verify 21 comparison spreads, each source page exactly once in order, and no structural label or fallback count. Verify both rewrites, the comma, printed reference updates and changed paired folios. Check that the unchanged list, note, adjacent words and later prose have no edit marks or bars.
- Validate each scorecard category against visible records and every index link against the expected source pairing. Reverse inputs must swap source sides and insertion/removal roles without changing the underlying edits. Do not require a fixed number of summary pages.

```sh
go test -count=1 -v -run '^TestCompare_RepaginationRecovery$' ./internal/diff
go test -count=1 -v -run '^TestEndToEnd_RepaginationCascade$' ./cmd/difolio
```

## 3. Optional local acceptance check

Only if the two original thesis PDFs are available locally, use a fresh directory. Do not overwrite the supplied report or commit any PDFs. Example for a POSIX shell:

```sh
work=$(mktemp -d) || exit 1
old=cerato-cacip-tesi-v0.4.pdf
new=cerato-cacip-tesi-v0.5.pdf
CGO_ENABLED=0 go build -o "$work/difolio" ./cmd/difolio
"$work/difolio" "$old" "$new" -o "$work/full.pdf"
"$work/difolio" "$old" "$new" --no-summary -o "$work/spreads.pdf"
"$work/difolio" "$old" "$new" --pages 2,10-12,16,33 --palette colorblind --show-shifts --show-connectors -o "$work/subset.pdf"
"$work/difolio" "$new" "$old" -o "$work/reverse.pdf"
printf 'Review output in %s\n' "$work"
```

1. Compare `full.pdf` to the [baseline](investigation.md). Follow links for the lower-page rewrite on 10 and the verification/validation rewrite on old 15 → new 16. The unchanged `ripetibili [5].` and the following relocated paragraph, list and footnote must have no edit marks.
2. Confirm new 11 is visible without `PAGE ADDED`; the reverse must not mark it `PAGE DELETED`. Check the 59 old and 60 revised pages occur once each. `spreads.pdf` should have 60 spreads for this pair; `full.pdf` adds the required summary pages.
3. Check printed reference changes on page 2 and the comma on old 32 → new 33. Inspect old 39 → new 40: the changed footer numbers remain visible without body highlights. Do not require exactly two index rows or use a reduction from the baseline 52 as the sole test.
4. Check the subset's six spread numbers, real source labels and links. Shifts may be outlined but do not count as changes. Counts must agree with the corresponding full-report spreads. No connectors enter a blank slot. Remove the scratch directory after inspection.

## 4. Verification gates

```sh
gofmt -l .
go vet ./...
go test -count=1 ./...
go test -race ./...
go test -count=1 -v -run 'Scale200PagesPerformance|20PagePerformanceTarget|BookScale500PagesBoundedMemory' ./internal/diff ./cmd/difolio
```

Expect empty formatting output and successful vet/tests. Do not use `-short` for the book-scale check. During implementation add `BenchmarkRepagination` covering long repetitive, completely rewritten and differently segmented text. Run `go test -run '^$' -bench Repagination -benchmem ./internal/diff` at increasing sizes and compare allocations; verify the matrix budget at its boundary as a unit test, not via a timing assertion. Keep all existing tests for reordered chapters, shift indicators, assets, empty pages, page subsets, accessibility, CLI errors and deterministic output passing.
