package diff

import (
	"math"

	"github.com/alberto-cerato/difolio/internal/model"
)

const connectorTextPad = 6.0

// buildSpreadConnectors computes same-spread gutter connector endpoints linking
// corresponding modified, deleted, added, and changed-asset blocks directly from
// the right edge of the left-page text to the left edge of the right-page text
// (ignoring empty inner page margins while never crossing over intervening text).
func buildSpreadConnectors(sp *SpreadDiff) {
	if sp.Kind != SpreadPaired || sp.OldPage == nil || sp.NewPage == nil {
		return
	}

	clampY := func(y, maxH float64) float64 {
		if maxH <= 0 {
			return math.Max(y, 0)
		}
		if y < 8 {
			return 8
		}
		if y > maxH-8 {
			return maxH - 8
		}
		return y
	}

	leftBodyRight := pageBodyRightEdge(sp.OldPage)
	rightBodyLeft := pageBodyLeftEdge(sp.NewPage)

	for _, mod := range sp.Modifications {
		if mod.LeftMarginSpan.IsEmpty() || mod.RightMarginSpan.IsEmpty() {
			continue
		}
		ly := clampY(mod.LeftMarginSpan.Mid(), sp.OldPage.Height)
		ry := clampY(mod.RightMarginSpan.Mid(), sp.NewPage.Height)
		lx := leftEdgeForBand(sp.OldPage, mod.LeftMacroBoxes, ly, leftBodyRight)
		rx := rightEdgeForBand(sp.NewPage, mod.RightMacroBoxes, ry, rightBodyLeft)
		sp.Connectors = append(sp.Connectors, GutterConnector{
			LeftX:  lx,
			LeftY:  ly,
			RightX: rx,
			RightY: ry,
			Kind:   ChangeModification,
		})
	}

	for _, del := range sp.Deletions {
		if !del.HasRightTarget || del.LeftMarginSpan.IsEmpty() {
			continue
		}
		ly := clampY(del.LeftMarginSpan.Mid(), sp.OldPage.Height)
		ry := clampY(del.RightTargetY, sp.NewPage.Height)
		lx := leftEdgeForBand(sp.OldPage, del.LeftBoxes, ly, leftBodyRight)
		rx := rightEdgeForBand(sp.NewPage, nil, ry, rightBodyLeft)
		sp.Connectors = append(sp.Connectors, GutterConnector{
			LeftX:  lx,
			LeftY:  ly,
			RightX: rx,
			RightY: ry,
			Kind:   ChangeDeletion,
		})
	}

	for _, add := range sp.Additions {
		if add.MarginSpan.IsEmpty() {
			continue
		}
		ry := clampY(add.MarginSpan.Mid(), sp.NewPage.Height)
		ly := ry
		if sp.NewPage.Height > 0 && sp.OldPage.Height > 0 {
			ly = clampY(ry*(sp.OldPage.Height/sp.NewPage.Height), sp.OldPage.Height)
		}
		lx := leftEdgeForBand(sp.OldPage, nil, ly, leftBodyRight)
		rx := rightEdgeForBand(sp.NewPage, add.Boxes, ry, rightBodyLeft)
		sp.Connectors = append(sp.Connectors, GutterConnector{
			LeftX:  lx,
			LeftY:  ly,
			RightX: rx,
			RightY: ry,
			Kind:   ChangeAddition,
		})
	}

	for _, ac := range sp.AssetChanges {
		if ac.LeftBBox != nil && ac.RightBBox != nil {
			ly := clampY(ac.LeftBBox.Center().Y, sp.OldPage.Height)
			ry := clampY(ac.RightBBox.Center().Y, sp.NewPage.Height)
			lx := math.Min(ac.LeftBBox.Right()+connectorTextPad, sp.OldPage.Width)
			rx := math.Max(ac.RightBBox.X-connectorTextPad, 0)
			sp.Connectors = append(sp.Connectors, GutterConnector{
				LeftX:  lx,
				LeftY:  ly,
				RightX: rx,
				RightY: ry,
				Kind:   ChangeAssetChanged,
			})
		}
	}
}

func leftEdgeForBand(page *model.Page, boxes []model.Rect, y, fallback float64) float64 {
	right := 0.0
	hasBox := false
	for _, b := range boxes {
		if !b.IsEmpty() && b.Right() > right {
			right = b.Right()
			hasBox = true
		}
	}
	// Never cross through other text sitting to the right of this block on the same row.
	if rowR, ok := rowRightEdgeAtY(page, y); ok && (!hasBox || rowR > right) {
		right = rowR
		hasBox = true
	}
	if !hasBox {
		right = fallback
	}
	x := right + connectorTextPad
	if page != nil && page.Width > 0 && x > page.Width {
		x = page.Width
	}
	return x
}

func rightEdgeForBand(page *model.Page, boxes []model.Rect, y, fallback float64) float64 {
	left := math.Inf(1)
	hasBox := false
	for _, b := range boxes {
		if !b.IsEmpty() && b.X < left {
			left = b.X
			hasBox = true
		}
	}
	// Never cross through other text sitting to the left of this block on the same row.
	if rowL, ok := rowLeftEdgeAtY(page, y); ok && (!hasBox || rowL < left) {
		left = rowL
		hasBox = true
	}
	if !hasBox {
		left = fallback
	}
	x := left - connectorTextPad
	if x < 0 {
		x = 0
	}
	return x
}

func rowRightEdgeAtY(page *model.Page, y float64) (float64, bool) {
	if page == nil {
		return 0, false
	}
	maxR := 0.0
	found := false
	for _, blk := range page.Blocks {
		for _, ln := range blk.Lines {
			if ln.BBox.IsEmpty() {
				continue
			}
			if y >= ln.BBox.Y-6 && y <= ln.BBox.Bottom()+6 {
				if ln.BBox.Right() > maxR {
					maxR = ln.BBox.Right()
					found = true
				}
			}
		}
	}
	return maxR, found
}

func rowLeftEdgeAtY(page *model.Page, y float64) (float64, bool) {
	if page == nil {
		return 0, false
	}
	minL := math.Inf(1)
	found := false
	for _, blk := range page.Blocks {
		for _, ln := range blk.Lines {
			if ln.BBox.IsEmpty() {
				continue
			}
			if y >= ln.BBox.Y-6 && y <= ln.BBox.Bottom()+6 {
				if ln.BBox.X < minL {
					minL = ln.BBox.X
					found = true
				}
			}
		}
	}
	return minL, found
}

func pageBodyRightEdge(page *model.Page) float64 {
	if page == nil || page.Width <= 0 {
		return 540
	}
	maxR := 0.0
	for _, blk := range page.Blocks {
		if !blk.BBox.IsEmpty() && blk.BBox.Right() > maxR {
			maxR = blk.BBox.Right()
		}
	}
	if maxR <= 0 {
		return math.Max(page.Width-54, page.Width*0.85)
	}
	return maxR
}

func pageBodyLeftEdge(page *model.Page) float64 {
	if page == nil || page.Width <= 0 {
		return 72
	}
	minL := math.Inf(1)
	for _, blk := range page.Blocks {
		if !blk.BBox.IsEmpty() && blk.BBox.X < minL {
			minL = blk.BBox.X
		}
	}
	if math.IsInf(minL, 1) {
		return math.Min(54, page.Width*0.15)
	}
	return minL
}
