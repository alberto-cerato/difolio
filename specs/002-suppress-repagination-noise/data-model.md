# Phase 1: Comparison data model

This is the canonical field dictionary for [tasks.md](tasks.md). Occurrence, token, match, evidence, edit and index names describe private comparison or rendering state, not mandatory exported types. Existing records use the Go names in `internal/model/document.go` and `internal/diff/compare.go`; `SpreadOverflow` is the proposed new `SpreadKind` value. The input hierarchy is immutable. No retained raw spans, duplicated PDFs, database or serialized API are required.

## Source occurrence and comparison token

| Field | Type | Constraints |
| --- | --- | --- |
| `Occurrence.Side` | `Side` | `SideLeft` for old, `SideRight` for new. |
| `Occurrence.SpreadPos` | `int` | Zero-based position in the complete aligned sequence, before filtering. |
| `Occurrence.PageNumber` | `int` | Positive 1-based source page, never an output ordinal. |
| `Occurrence.Block`, `Occurrence.Column`, `Occurrence.Line`, `Occurrence.Word` | `int` | Valid zero-based positions in the analyzed page, in layout reading order. Enumerate lines within the block. |
| `Word.LineIndex` | `int` | Existing position within the line, **not** the block's line number. |
| `Occurrence.Role` | role | Body (including lists and contents), linked note, running header or running footer. Default to body when uncertain. |
| `Occurrence.Flow` | flow identifier | Exactly one compatible body sequence, linked note or running slot per occurrence. Use [research §4](research.md#4-how-do-we-isolate-page-furniture-without-dropping-footnotes); never divide by invalid page dimensions. |
| `Occurrence.Text`, `Occurrence.Normalized` | `string` | Reference original spelling and whitespace-trimmed spelling; preserve punctuation, case and numbers. |
| `Occurrence.Box` | `model.Rect` | Original page-space geometry. Invalid or empty boxes cannot create marks or expand neighboring boxes. |
| `Token.Key` | `string` | Literal by default. Allow only the [verified wrap exceptions](research.md#3-what-counts-as-the-same-word). |
| `Token.Parts` | ordered occurrence references | Nonempty, same side and flow; retain every constituent box across breaks. Consume all parts together or none. |

## Correspondence and content edit

| Field | Type | Constraints |
| --- | --- | --- |
| `Match.Old`, `Match.New` | token ranges | Equal ordered keys, nonempty half-open ranges within compatible flows. Primary matches are monotonic. Each occurrence has at most one counterpart. |
| `Match.Evidence` | kind | Exact block, verified phrase, contextual continuation, local alignment or same-spread reorder recovery. Reorder recovery may use only unused occurrences and cannot independently prove overflow. |
| `Edit.Old`, `Edit.New` | optional token ranges | Unmatched ranges with original locations through `Token.Parts`. At least one side present. Never emit an edit for an equal run. |
| `Edit.Kind` | kind | Removal (old only), insertion (new only) or replacement (corresponding residuals in one passage). Group substitutions on one paired line as one modification. |

A moved match is repaginated content, not an edit. Split edits by actual spread and side. A replacement spanning spreads creates one visible modification record on each affected spread, not a synthetic structural increment. Retain the existing same-spread deletion anchors. Do not generate marks, bars or connectors for an absent side.

### Annotation geometry

| Field | Type | Constraints |
| --- | --- | --- |
| `RegionAnnotation.Boxes`, `RegionAnnotation.MarginSpan` | `[]model.Rect`, `model.YRange` | Added words on the right and their affected vertical band. |
| `DeletionAnnotation.LeftBoxes`, `DeletionAnnotation.LeftMarginSpan` | `[]model.Rect`, `model.YRange` | Removed words on the left and their affected band. |
| `DeletionAnnotation.HasRightTarget`, `DeletionAnnotation.RightTargetY` | `bool`, `float64` | Target is valid only on a paired spread with a right page. Interpolate within the right page for connectors; no right-side deletion mark. |
| `ModificationAnnotation.LeftMicroDeletions`, `ModificationAnnotation.RightMicroAdditions` | `[]model.Rect` | Visible changed words on each present side; at least one side has drawable changes per emitted record. |
| `ModificationAnnotation.LeftMacroBoxes`, `ModificationAnnotation.RightMacroBoxes` | `[]model.Rect` | Affected line geometry for connector placement, not full-line fills. No boxes on absent sides. |
| `ModificationAnnotation.LeftMarginSpan`, `ModificationAnnotation.RightMarginSpan` | `model.YRange` | Affected bands only; draw a bar only where changed words exist. |
| `ShiftAnnotation.Side`, `ShiftAnnotation.BBox` | `Side`, `model.Rect` | Unchanged moved material on the target page. Group adjacent fragments only within the same page and compatible column. |
| `ShiftAnnotation.CrossPage`, `ShiftAnnotation.SourcePageNumber` | `bool`, `int` | Different source and target pages qualify regardless of displacement; retain the positive original page number for cross-page moves. Otherwise use the existing displacement threshold. Never count shifts as edits. |

## Gap evidence and spread state

| Field | Type | Constraints |
| --- | --- | --- |
| `Gap.Matches` | ordered match references | Consumed primary matches on the present side. Exclude running lines, reused duplicates, isolated note markers and reorder-only matches. Notes can support their linked passage. |
| `Gap.CounterpartRanges` | ordered source ranges | Opposite-side portions for those matches, with original page numbers and offsets. |
| `Gap.Continuation` | `bool` | True only for a verified sequence crossing the break on one side or consecutive gap runs mapping to adjoining portions of neighboring counterpart pages. A short tail or consecutive gap must extend a proven run without skipping unrelated material. |
| `Gap.IndependentSection` | `bool` | True for a separate unmatched section, e.g. a new heading with its own unmatched body, or a standalone unmatched passage outside the continuing sequence. A replaced word between matched portions of the same passage is not an independent section. A block break alone proves neither case. |
| `SpreadDiff.Kind` | `SpreadKind` | One of the four states below. Resolve before assets, connectors, page selection and counts. |
| `SpreadDiff.OldPage`, `SpreadDiff.NewPage` | `*model.Page` | Presence follows the state table. Never both nil. Classification cannot change page order, duplicate or drop a real page. |

**First applicable rule wins**, symmetrically for additions and deletions:

1. Two real pages remain paired.
2. For a one-sided page retain structural status if blank, furniture-only, asset-only, or an independent section is present. This takes precedence over any matched carry-over. A new asset alone on an otherwise proven text continuation is an asset edit, not an independent section.
3. Otherwise use overflow if continuity is proven and every residual passage is accounted for as a local edit within the continuing passage (including a linked note). An unchanged continuation has no residuals. Accept consecutive gaps only along verified contiguous matches, including at the document ends.
4. Without such proof retain structural status. Never use page-count differences, a zero edit count or shared boilerplate alone as proof. In all states mark only genuine unmatched content. See [mixed-page examples](research.md#5-when-is-a-one-sided-spread-overflow).

| Final kind | Old page | New page | Missing slot and counting rule |
| --- | --- | --- | --- |
| `SpreadPaired` | Present | Present | Both originals; count actual annotations only. |
| `SpreadPageAdded` | Absent | Present | Hatched `PAGE ADDED`; fallback one addition only when otherwise empty. |
| `SpreadPageDeleted` | Present | Absent | Hatched `PAGE DELETED`; fallback one deletion only when otherwise empty. |
| `SpreadOverflow` | Present or absent | Opposite of old presence | White missing slot; no structural count. Actual edits still count. |

## Summary and navigation

| Field | Type | Constraints |
| --- | --- | --- |
| `SpreadDiff.SpreadIndex` | `int` | Positive 1-based original spread index, unchanged by page selection. |
| `SpreadDiff.Additions`, `SpreadDiff.Deletions`, `SpreadDiff.Modifications` | slices of `RegionAnnotation`, `DeletionAnnotation`, `ModificationAnnotation` respectively | Final visible text records for this spread only. No duplicate whole-block records. |
| `SpreadDiff.Shifts` | `[]ShiftAnnotation` | Independent of edits and totals, drawn only when requested. |
| `SpreadDiff.AssetChanges` | `[]AssetAnnotation` | Genuine asset changes including those on one-sided pages. |
| `SpreadDiff.Connectors` | `[]GutterConnector` | Only within paired spreads; never bridge a missing slot. |
| `SpreadDiff.Summary` | `PageChangeSummary` | Derived from final kind and annotations; no provisional gap counts. |
| `PageChangeSummary.Kind`, `PageChangeSummary.SpreadIndex` | `SpreadKind`, `int` | Mirror the final spread kind and original 1-based index. |
| `PageChangeSummary.OldPageNumber`, `PageChangeSummary.NewPageNumber` | `int` | Actual 1-based source numbers; zero only for an absent side, never printed. |
| `PageChangeSummary.Additions`, `PageChangeSummary.Deletions`, `PageChangeSummary.Modifications`, `PageChangeSummary.VisualAssetChanges` | `int` | Nonnegative per-category record counts, with structural fallback only as defined above. |
| `PageChangeSummary.HasChanges` | derived `bool` method | True for a positive total or a structural addition/deletion; not for overflow or movement alone. |
| `Scorecard.Additions`, `Scorecard.Deletions`, `Scorecard.Modifications`, `Scorecard.VisualAssetChanges` | `int` | Nonnegative sums of the corresponding counts on retained spreads only. |
| `ChangeIndex.Row` | derived label | One row per retained changed spread, ascending by index. Show only present source numbers; only structural kinds receive structural labels. |
| `ChangeIndex.Link` | PDF destination | Reference the actual filtered spread by its list position, independent of original numbering or summary pagination. |

## Lifetime and transitions

Analyze pages once → align provisionally → identify roles and flows → verify matches → project residual edits, shifts and gap evidence → finalize kinds → handle assets and connectors → select spreads → aggregate and render. Release temporary matrices per interval and matching indexes after use. Retain no document-wide word matrix or raw extraction buffers.
