package diff

import (
	"errors"
	"fmt"
	"time"

	"github.com/alberto-cerato/difolio/internal/model"
)

// ErrEmptyPageSelection is returned when a syntactically valid --pages filter matches zero spreads.
var ErrEmptyPageSelection = errors.New("page filter matches no spreads in documents")

// SpreadKind describes how a comparison spread pairs left and right pages.
type SpreadKind int

const (
	// SpreadPaired pairs an old page on the left with a new page on the right.
	SpreadPaired SpreadKind = iota
	// SpreadPageAdded pairs a "PAGE ADDED" placeholder on the left with an added new page on the right.
	SpreadPageAdded
	// SpreadPageDeleted pairs a deleted old page on the left with a "PAGE DELETED" placeholder on the right.
	SpreadPageDeleted
	// SpreadOverflow preserves a one-sided continuation without a structural label.
	SpreadOverflow
)

// ChangeKind classifies a semantic difference for scorecard and connector attribution.
type ChangeKind int

const (
	ChangeAddition ChangeKind = iota
	ChangeDeletion
	ChangeModification
	ChangeAssetAdded
	ChangeAssetRemoved
	ChangeAssetChanged
	ChangeShift
)

// Side identifies which half of a comparison spread an annotation targets.
type Side int

const (
	SideLeft Side = iota
	SideRight
	SideBoth
)

// RegionAnnotation represents an added text region and its outer margin indicator span.
type RegionAnnotation struct {
	Boxes      []model.Rect
	MarginSpan model.YRange
}

// DeletionAnnotation represents deleted left-page text and its corresponding right-page hairline target.
type DeletionAnnotation struct {
	LeftBoxes      []model.Rect
	LeftMarginSpan model.YRange
	RightTargetY   float64
	HasRightTarget bool
}

// ModificationAnnotation represents a two-tier macro/micro modification across left and right pages.
type ModificationAnnotation struct {
	LeftMacroBoxes      []model.Rect
	RightMacroBoxes     []model.Rect
	LeftMarginSpan      model.YRange
	RightMarginSpan     model.YRange
	LeftMicroDeletions  []model.Rect
	RightMicroAdditions []model.Rect
}

// AssetAnnotation represents an embedded image or vector drawing group difference.
type AssetAnnotation struct {
	Side      Side
	LeftBBox  *model.Rect
	RightBBox *model.Rect
	Badge     string // "IMG CHANGED", "IMG ADDED", or "IMG REMOVED"
}

// ShiftAnnotation marks an unchanged block or asset whose coordinates shifted beyond ShiftThreshold.
type ShiftAnnotation struct {
	Side             Side
	BBox             model.Rect
	CrossPage        bool
	SourcePageNumber int
}

// GutterConnector links corresponding left and right text-edge anchors across the inner margins and gutter.
type GutterConnector struct {
	LeftX  float64
	LeftY  float64
	RightX float64
	RightY float64
	Kind   ChangeKind
}

// PageChangeSummary holds per-spread change counts for the Summary Cover Page index.
type PageChangeSummary struct {
	SpreadIndex        int
	OldPageNumber      int
	NewPageNumber      int
	Kind               SpreadKind
	Additions          int
	Deletions          int
	Modifications      int
	VisualAssetChanges int
}

// Total returns the total number of changes on this spread.
func (s PageChangeSummary) Total() int {
	return s.Additions + s.Deletions + s.Modifications + s.VisualAssetChanges
}

// HasChanges reports whether this spread contains any semantic or structural difference.
func (s PageChangeSummary) HasChanges() bool {
	return s.Total() > 0 || s.Kind == SpreadPageAdded || s.Kind == SpreadPageDeleted
}

// Scorecard aggregates change counts across all spreads included in a DiffResult.
type Scorecard struct {
	Additions          int
	Deletions          int
	Modifications      int
	VisualAssetChanges int
}

// TotalChanges returns the sum of all four diff categories.
func (s Scorecard) TotalChanges() int {
	return s.Additions + s.Deletions + s.Modifications + s.VisualAssetChanges
}

// SpreadDiff holds all pages, annotations, connectors, and summary data for one spread.
type SpreadDiff struct {
	SpreadIndex   int
	Kind          SpreadKind
	OldPage       *model.Page
	NewPage       *model.Page
	Additions     []RegionAnnotation
	Deletions     []DeletionAnnotation
	Modifications []ModificationAnnotation
	AssetChanges  []AssetAnnotation
	Shifts        []ShiftAnnotation
	Connectors    []GutterConnector
	Summary       PageChangeSummary
}

// DiffResult is the complete output of comparing two analyzed documents.
type DiffResult struct {
	OldMeta     model.DocumentMeta
	NewMeta     model.DocumentMeta
	GeneratedAt time.Time
	Spreads     []SpreadDiff
	Scorecard   Scorecard
}

// PageSet represents a validated set of 1-based inclusive spread indices from --pages.
type PageSet struct {
	selected map[int]struct{}
}

// NewPageSet constructs a PageSet from a slice of 1-based page numbers.
func NewPageSet(pages []int) *PageSet {
	m := make(map[int]struct{}, len(pages))
	for _, p := range pages {
		if p > 0 {
			m[p] = struct{}{}
		}
	}
	return &PageSet{selected: m}
}

// Contains reports whether the 1-based spread index is included in the PageSet.
func (ps *PageSet) Contains(index int) bool {
	if ps == nil {
		return true
	}
	_, ok := ps.selected[index]
	return ok
}

// Options configures Compare behavior.
type Options struct {
	ShiftThreshold float64
	PageRange      *PageSet
	Now            func() time.Time
}

// Compare runs content-aware page alignment, document-wide semantic text diffing,
// visual-asset diffing, gutter connector calculation, optional --pages filtering,
// and scorecard aggregation.
func Compare(oldDoc, newDoc model.Document, opts Options) (DiffResult, error) {
	shiftThreshold := opts.ShiftThreshold
	if shiftThreshold <= 0 {
		shiftThreshold = 4.0
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	pairs := alignPages(oldDoc.Pages, newDoc.Pages)
	spreads := make([]SpreadDiff, len(pairs))
	for i, pp := range pairs {
		spreads[i] = SpreadDiff{
			SpreadIndex: i + 1,
			Kind:        pp.kind,
			OldPage:     pp.oldPage,
			NewPage:     pp.newPage,
		}
	}

	// Run document-wide semantic text diffing across all aligned spreads before page filtering
	// so cross-page reflow suppression stays accurate even when --pages selects a subset.
	diffTextDocumentWide(spreads, shiftThreshold)

	for i := range spreads {
		diffSpreadAssets(&spreads[i], shiftThreshold)
		buildSpreadConnectors(&spreads[i])
	}

	// Apply optional --pages subset filter on 1-based aligned spread indices.
	if opts.PageRange != nil {
		filtered := make([]SpreadDiff, 0, len(spreads))
		for _, sp := range spreads {
			if opts.PageRange.Contains(sp.SpreadIndex) {
				filtered = append(filtered, sp)
			}
		}
		if len(filtered) == 0 {
			return DiffResult{}, fmt.Errorf("%w (document has %d aligned spreads)", ErrEmptyPageSelection, len(spreads))
		}
		spreads = filtered
	}

	var sc Scorecard
	for i := range spreads {
		sp := &spreads[i]
		oldNum, newNum := 0, 0
		if sp.OldPage != nil {
			oldNum = sp.OldPage.Number
		}
		if sp.NewPage != nil {
			newNum = sp.NewPage.Number
		}
		summary := PageChangeSummary{
			SpreadIndex:        sp.SpreadIndex,
			OldPageNumber:      oldNum,
			NewPageNumber:      newNum,
			Kind:               sp.Kind,
			Additions:          len(sp.Additions),
			Deletions:          len(sp.Deletions),
			Modifications:      len(sp.Modifications),
			VisualAssetChanges: len(sp.AssetChanges),
		}
		// Count an inserted or deleted orphan blank/structural page as at least 1 change if empty.
		if sp.Kind == SpreadPageAdded && summary.Total() == 0 {
			summary.Additions = 1
		}
		if sp.Kind == SpreadPageDeleted && summary.Total() == 0 {
			summary.Deletions = 1
		}
		sp.Summary = summary

		sc.Additions += summary.Additions
		sc.Deletions += summary.Deletions
		sc.Modifications += summary.Modifications
		sc.VisualAssetChanges += summary.VisualAssetChanges
	}

	return DiffResult{
		OldMeta:     oldDoc.Meta(),
		NewMeta:     newDoc.Meta(),
		GeneratedAt: nowFn(),
		Spreads:     spreads,
		Scorecard:   sc,
	}, nil
}
