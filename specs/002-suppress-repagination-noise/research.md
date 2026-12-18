# Phase 0: Repagination research

The [investigation](investigation.md) records the source evidence and the baseline report. The findings below resolve the design questions for [FR-001–005](spec.md). They are design decisions, not results from an implemented matcher.

## 1. When do block boundaries matter?

**Decision:** Keep the existing weighted page alignment and strong exact block anchors. Compare ordered words across the *whole interval* between reliable anchors before committing to one-to-one pairing or emitting changes. Use the same word correspondence for annotation and continuation evidence.

**Rationale:** In the thesis, identical text is grouped as 75 + 2 versus 77 words and 148 versus 83 + 1 + 64. `internal/layout/blocks.go` groups each page independently. `internal/diff/text.go` matches normalized block hashes, excludes short cross-spread anchors, then compares words only inside individually paired blocks. A valid match can therefore strand the rest of the passage. Short text should extend an established sequence without becoming a global anchor. Preserve column order from `internal/layout/order.go`; do not sort all words by height.

**Alternatives considered:** Lowering the block similarity cutoff still consumes one counterpart. Removing the short-block guard lets folios split body matches. Repartitioning layout to force identical paragraphs cannot handle every page break. A page filter conceals errors and loses context.

## 2. How can word alignment stay bounded and deterministic?

**Decision:** Bound temporary work without treating displacement as evidence of deletion. Use this sequence on each unresolved interval of a compatible flow:

1. Trim common ends, verify candidate matches by literal token comparison and chain non-overlapping unique five-word then three-word phrases in increasing order on both sides. Extend confirmed runs forward and backward without crossing another match. Do not use a hash alone as proof.
2. Before local fallback, search the **entire remaining interval** on both sides. When short phrases repeat, index longer contexts (16, 32, then 64 words) in separate passes. Retain the first position and a uniqueness flag per key, verify unique pairs, and chain and extend again. A phrase may be thousands of words away. Use fixed passes and discard each index after use; never expand all pairs of repeated positions.
3. For identical repeated units bounded by verified neighbors, match occurrences in reading order from the confirmed edges. Consume each at most once and expose the surplus. If placements are indistinguishable, use stable order, not a claim about which physical copy the author edited. Do not use ambiguous copies to prove overflow.
4. Use local longest-common-subsequence alignment only when the matrix including sentinels fits 250,000 cells (check by division before allocation). Process disjoint gaps sequentially. For larger unresolved gaps, use progressing 64-token lookahead per side as a last resort, never as the maximum document displacement. Do not consume the opposite sequence just because a local window fails. Preserve verified anchors and unmatched residuals, advance a frontier on every iteration and never rebuild an interval-wide index per token.

These are internal budgets. Verify exact change regions in both directions for large insertions and repeated text, including an interior repeat between two edits that cannot be handled by stripping a common suffix. Measure allocations separately.

**Rationale:** `wordLCSFlags` currently allocates a full table. Extending it directly to the document would make a long rewrite unsafe. Compact word references and linear phrase indexes plus bounded scratch space preserve the streaming pipeline. Prefer longer contextual matches, then smaller displacement and earlier old/new positions. Resolve ties by source order, not map iteration. Each physical occurrence is consumed at most once; a repeated heading or list item cannot cancel another occurrence. Preserve same-spread reconciliation for unmatched reordered passages, using only unused occurrences and the same bounds. Unsupported residuals stay visible.

**Alternatives considered:** Global word matrices grow quadratically. A bag of words loses ordering and duplicates. Fixed page windows alone miss long reflow. A new diff library is unnecessary: the existing Go matching and geometry primitives cover the needed operations. Test the bounds on repeated and fully rewritten inputs; a fallback must make progress even without matches.

## 3. What counts as the same word?

**Decision:** Prefer literal, whitespace-trimmed tokens. Consider a join only between letters at a physical break within a verified continuous passage (including a page break). Do not cross unrelated columns, lists or note boundaries. Keep both source boxes. Apply the first supported case:

| Evidence | Decision |
| --- | --- |
| The intact counterpart retains the hyphen (`well-` / `known` → `well-known`) | Join while preserving the hyphen. |
| Explicit soft hyphen at the break, with matching joined spelling and compatible neighboring text | Ignore only that discretionary mark. |
| Ordinary line-end hyphen, matching unhyphenated counterpart and matching flanking words, **plus** independent evidence of discretionary use, e.g. the same word appears unhyphenated elsewhere in the source with the same surrounding phrase | Accept the wrap (`investi-` / `gation` → `investigation`). |
| No physical break, conflicting spelling evidence, or insufficient corroboration for a visible hyphen | Preserve the difference, including `re-sign` → `resign`. |

Never collapse internal hyphens, numeric punctuation or case globally. An ambiguous break alone cannot establish author intent.

**Rationale:** `normalizeToken` currently trims whitespace. `model.Word` retains spelling and geometry but does not reveal the author's intent for an ambiguous printed dash. A literal `re-sign` versus `resign`, comma, change of case, decimal mark, or changed reference must survive. Never remove all soft hyphens inside arbitrary identifiers or change the source page.

**Alternatives considered:** Stripping punctuation hides genuine differences. Joining all adjacent lines conflates different words. Rewriting the PDF or altering extraction globally is not needed.

## 4. How do we isolate page furniture without dropping footnotes?

**Decision:** Classify roles in the following order. No role suppresses literal edits.

1. **Linked note:** Require a matching body callout and note marker, plus separation from the prose or smaller type. Attach following note lines in reading order until the next marker or role boundary. Match notes in callout order using adjacent body context, not a number alone. Keep the callout with its body text.
2. **Running slot:** Consider isolated edge lines outside the body on at least two distinct pages. Require the same edge, compatible alignment and relative baseline (within one line height after scaling to the same page height), plus repeated wording, a repeated label template or an advancing folio sequence. Treat mirrored outer folios as equivalent alignment. On a two-page document require both pages to agree on the slot and also show separation from body text or distinct typography. Invalid dimensions or insufficient evidence leave the line in normal content.
3. **Literal comparison:** Mask variable numbers only when identifying a template. Compare actual contents in corresponding slots on paired spreads. A repeated heading copied onto overflow or extended at a section boundary is not a new heading if it matches the same continuing section. Do not invent a counterpart for an overflow folio. Preserve changed wording or numbers on paired pages and any independent unmatched text. Contents entries stay in the body.

Two-page controls: isolated `Page 1` and `Page 2` on matching bottom baselines qualify; a changed total in `Page 1 of 3` stays visible. A superscript-linked small two-line footnote takes precedence over that slot. An isolated `3` in a table, a bottom paragraph without a matching slot, or a single-page numeric label remains content. Test inconsistent margin placement and missing running lines without dropping text.

**Rationale:** Repeated headers and isolated page numbers can interrupt an otherwise continuous passage. Conversely, the moved thesis footnote ends with two words, and its marker is a separate block. Position, length or digits alone cannot distinguish the two. The existing footer, chapter reorder and column tests protect these distinctions.

**Alternatives considered:** Ignoring top and bottom bands loses edits, including notes. A single interleaved stream makes relocated notes look like reordered prose. Comparing page numbers as global prose contradicts existing anchor regressions.

## 5. When is a one-sided spread overflow?

**Decision:** Keep `internal/diff/align.go` gaps provisional until word matching finishes. Apply the [decision table](data-model.md#gap-evidence-and-spread-state) identically in both directions. Separate the structural decision from which words changed. Each letter below represents a passage, not a single matched word:

| Old pages | New pages (`/` separates pages) | Expected result for the one-sided middle page |
| --- | --- | --- |
| `A B C / D E F` | `A B / C D / E F` | Overflow; both carried portions remain clean. |
| `A B C / D E F` | `A B / C′ D / E F` | Overflow when C′ differs by a word between verified matches in C. Mark that replacement only. |
| `A B C / D E F` | `A B / C X Y Z / D E F` | Structural when X is a separate new heading with new body Y Z. Mark X Y Z but not C. |
| `A B / D E F` | `A B / D E F / D E F` | One structural copy; do not reuse the original to justify both. |

A short continuation needs a verified neighboring run, not an arbitrary minimum length. Do not infer independence solely from whitespace, a changed block boundary or a page-count difference.

**Rationale:** New page 11 contains old 10's following paragraph and note and old 11's list. The one-sided slot is necessary for page placement, but a whole-page label is not. A blank inserted page can also have zero text changes. A copy can resemble a neighbor even though the original occurrence is already matched.

**Alternatives considered:** A fixed overlap percentage cannot distinguish repeated boilerplate from a true continuation and rejects short trailing fragments. Pairing by ordinal would displace later pages. Discarding gaps or duplicating the opposite page breaks navigation and page conservation.

## 6. Which consumers must understand overflow?

**Decision:** Add one explicit `SpreadOverflow` kind. Infer side from the sole page. Use the existing mirrored slot geometry but leave the absent slot white. Restrict structural labels, hatching, synthetic counts and unconditional index eligibility to true additions/deletions. Show the real source page on any changed overflow row. Compare assets on one-sided pages by page presence, not just by structural kind. Preserve paired asset matching and paired-only connectors. Finish document matching before applying `--pages`.

**Rationale:** `internal/render/spread.go` currently hatches any nil side. `PageChangeSummary.HasChanges` treats every non-paired kind as a change; `Compare` supplies a count to empty structural pages. `diffSpreadAssets` otherwise returns early on a missing side. `formatSpreadLabel` would print a nonexistent page zero. Fixing any one consumer alone leaves inconsistent output. `internal/render/summary.go` already links via the filtered spread's position; keep this independent of cover pagination.

**Alternatives considered:** Treating overflow as paired violates two-page assumptions. Hiding only the index row leaves incorrect counts and overlays. Suppressing all assets on overflow loses actual changes. Cross-document image relocation inference is outside this native-text fix.

## 7. Validation and integration

**Decision:** Use existing Go fixtures and generated PDFs, pdfcpu inspection of decoded spread streams and link destinations, and fixed-time CLI tests. Keep pflag parsing, the single binary, and streaming extraction unchanged. Include paired negative controls (changed versus unchanged notes, true blank pages versus overflow, duplicate versus moved list entry). Check the local thesis pair separately.

**Rationale:** Unit tests isolate semantic mistakes from drawing mistakes. The existing 20/200/500-page tests check runtime and retained heap but not worst-case temporary word matrices; a large repetitive-gap benchmark complements them. No additional runtime or test dependency is needed.

**Alternatives considered:** Snapshotting the private thesis PDFs is nonportable. Checking only the number of indexed pages cannot prove correctness: real printed page numbers still differ on many spreads. No unresolved design questions remain for task generation.
