# Feature Specification: Suppress Repagination Noise

**Feature Branch**: Not created; no branch hook configured.

**Created**: 2026-12-18

**Status**: Draft

**Input**: A reviewer comparing `cerato-cacip-tesi-v0.4.pdf` and `cerato-cacip-tesi-v0.5.pdf` expected the review to focus on the rewrite at the bottom of page 10 and the rewrite on revised page 16. The existing report indexes 52 changed spreads. [Investigation and reproduction](investigation.md).

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Distinguish edits from repagination (Priority: P1)

A reviewer compares two versions of a long PDF after an expanded paragraph pushes existing material onto later pages. The comparison marks what was rewritten and leaves relocated text readable without change marks.

**Why this priority**: An apparent cascade of additions and deletions hides the edits the reviewer needs to find.

**Independent Test**: Compare a pair where a local rewrite moves a paragraph, a list, and a footnote across a page break, changes their line wrapping, and produces an additional physical page.

**Acceptance Scenarios**:

1. **Given** a local rewrite that moves or splits otherwise unchanged text across pages, **When** the reviewer compares both versions, **Then** the rewrite is marked at its actual locations and no unchanged body text, list, or footnote is marked as a content edit.
2. **Given** two versions with different page counts solely because existing material flowed onto extra pages after the rewrite, **When** the report is opened, **Then** every input page is still viewable and no extra page is labeled or counted as a whole-page addition solely due to that reflow.
3. **Given** a document with a genuinely inserted or removed page of independent content, **When** the comparison is generated, **Then** it still reports the structural page change and shows the corresponding placeholder.
4. **Given** a one-sided page containing carried-over prose, **When** the reviewer compares an edit inside that prose with a separate case introducing an independent section on the same page, **Then** only the second case receives a structural label. Both cases mark the actual edits and leave the carried-over words clean.

---

### User Story 2 - Preserve genuine edits while removing false positives (Priority: P2)

A reviewer wants a faithful comparison: both major rewrites and small edits remain visible, even when reflow changes where they appear.

**Why this priority**: Fixing false positives must not hide real edits, including punctuation and page-reference updates that matter when proofreading.

**Independent Test**: Compare the supplied thesis PDFs with the existing command. Inspect the summary, the two rewrite regions, the contents-page references, and the comma edit.

**Acceptance Scenarios**:

1. **Given** the supplied revisions, **When** the reviewer opens the report, **Then** the rewrite near the bottom of old and new page 10 and the rewrite from old page 15 to new page 16 are marked and reachable from the change index.
2. **Given** those same revisions, **When** the reviewer examines the other differences, **Then** the page 2 contents-page reference updates and the inserted comma from old page 32 to new page 33 remain visible, without marking neighboring unchanged prose.
3. **Given** a change to a body number, a footnote's wording, a contents entry's title or printed page reference, or numeric punctuation such as a decimal separator, **When** the comparison is generated, **Then** the change remains visible.

### Edge Cases

- `investi-` at a line end followed by `gation` can correspond to `investigation` when the break is demonstrably discretionary. A wrapped `well-known` still matches `well-known`; `re-sign` versus `resign` and `10.5` versus `10,5` are edits.
- If five identical paragraphs become four, report one removal, not five changes or none. Preserve a short list continuation even after a long insertion.
- On a two-page report, distinguish repeated edge labels from a numbered note linked to the body. A section header repeated solely because the section occupies another page is not a heading rewrite.
- An inserted blank or image-only page is not text overflow. A new image on a page of continuing prose is still an asset change. Page selection and shift display must not alter content matching.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The comparison MUST recognize unchanged native text across line, region and page breaks, including after long insertions. It MUST treat a split word as unchanged when counterpart spelling and surrounding context establish discretionary wrapping. If a visible hyphen is ambiguous, preserve the difference. Only genuine edits receive content marks, counts or index entries.
- **FR-002**: The comparison MUST preserve each input page once in order and classify one-sided pages using document-wide correspondence. Verified continuation, including an edit within the continuing passage, MUST NOT receive a whole-page label or structural count. An independent inserted or removed section takes precedence on a mixed page. Without proven continuity, retain the structural label and count. In either case, never highlight matched carried-over text as a new or removed passage.
- **FR-003**: Running headers, footers and page numbers MUST be compared separately from body text and linked footnotes. Actual running-text and displayed-number changes remain visible in their own regions. Position or digits alone MUST NOT exclude content from comparison.
- **FR-004**: Reflow suppression MUST preserve actual text differences, including punctuation, body numbers, footnote wording, and printed contents titles and page references. Genuine asset and structural changes MUST remain reviewable.
- **FR-005**: Detected changes MUST be reflected consistently in visible highlights and margin indicators, scorecard totals, and change-index entries. Unmarked spreads MUST remain in the full report unless excluded with the existing page subset option. Index entries MUST identify both source page numbers on paired spreads and only the present source page on one-sided spreads. Never display a missing page as zero, use an output PDF ordinal in place of a source number, or label overflow as a structural edit.

### Key Entities *(include if feature involves data)*

- **Content edit**: Changed wording, an explicit punctuation or navigation difference, a changed asset, or a genuine structural change associated with its original and revised locations as applicable.
- **Repaginated content**: Existing content whose line wrapping, placement, or page membership changed without rewriting the content.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: For the supplied thesis pair, the change index links to both rewrites (revised pages 10 and 16). The report has zero highlights on unchanged native text and zero false whole-page labels, while still marking the real contents-page updates and comma edit.
- **SC-002**: On a controlled fixture where a rewrite forces unchanged paragraphs, a list, and a footnote onto later pages, all locations of the rewrite are reviewable and none of the unchanged content is highlighted or counted as an edit. On a companion fixture with a real whole-page insertion or deletion, every structural change is reported.
- **SC-003**: In a fixture containing a printed contents page-reference update, an inserted comma, and changes to a body number, a footnote, and a contents title, all five edits are marked. No spread containing only reflowed, unchanged content is listed in the change index.
- **SC-004**: In a generated 20-to-21-page comparison and its reverse, both rewrites, the comma, changed contents references and changed running numbers are visible. All source pages appear once in order; no unchanged prose, list or footnote is marked, no false structural label appears, and every index link reaches the intended spread.
- **SC-005**: On controlled passages with 200- and 1,000-word insertions before repetitive text, the only body edits are the inserted words (removed words in reverse). A chapter redistributed across pages has no false edits; a replaced chapter remains marked and matching resumes in the unchanged following section.

## Assumptions

- Source page numbers refer to the 1-based positions within the input PDFs. The report retains the original side-by-side review experience; this is not a changed-spreads-only export.
- The existing comparison command remains unchanged. This feature suppresses false positives, not categories of genuine differences.
- The supplied PDFs are local diagnostic inputs. Automated regression fixtures should reproduce these behaviors without depending on distributing the thesis PDFs.
- This feature addresses native PDF text and reflow. OCR, merged views, editing, and changes to the existing visual design are out of scope.
