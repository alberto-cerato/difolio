package diff

import (
	"math"
	"sort"
)

// diffSpreadAssets compares visual assets (embedded raster images and non-trivial vector
// drawing groups) on a single aligned spread, populating AssetChanges and Shifts.
func diffSpreadAssets(sp *SpreadDiff, shiftThreshold float64) {
	// Overflow has one real page too. Text continuity cannot suppress assets.
	switch {
	case sp.OldPage == nil && sp.NewPage != nil:
		for _, a := range sp.NewPage.Assets {
			bb := a.BBox
			sp.AssetChanges = append(sp.AssetChanges, AssetAnnotation{
				Side:      SideRight,
				RightBBox: &bb,
				Badge:     "IMG ADDED",
			})
		}
		return
	case sp.NewPage == nil && sp.OldPage != nil:
		for _, a := range sp.OldPage.Assets {
			bb := a.BBox
			sp.AssetChanges = append(sp.AssetChanges, AssetAnnotation{
				Side:     SideLeft,
				LeftBBox: &bb,
				Badge:    "IMG REMOVED",
			})
		}
		return
	}

	if sp.OldPage == nil || sp.NewPage == nil {
		return
	}

	oldAssets := sp.OldPage.Assets
	newAssets := sp.NewPage.Assets
	matchedOld := make([]bool, len(oldAssets))
	matchedNew := make([]bool, len(newAssets))

	// Pass 1: Match unchanged visual assets (identical kind, visual digest, and bounding size within 2pt).
	type exactCand struct {
		oi   int
		ni   int
		dist float64
	}
	var exacts []exactCand
	for i, oa := range oldAssets {
		for j, na := range newAssets {
			if oa.Kind != na.Kind || oa.VisualDigest != na.VisualDigest {
				continue
			}
			if math.Abs(oa.BBox.Width-na.BBox.Width) <= 2.0 && math.Abs(oa.BBox.Height-na.BBox.Height) <= 2.0 {
				exacts = append(exacts, exactCand{oi: i, ni: j, dist: oa.BBox.DistanceTo(na.BBox)})
			}
		}
	}
	sort.Slice(exacts, func(i, j int) bool {
		if exacts[i].dist != exacts[j].dist {
			return exacts[i].dist < exacts[j].dist
		}
		if exacts[i].oi != exacts[j].oi {
			return exacts[i].oi < exacts[j].oi
		}
		return exacts[i].ni < exacts[j].ni
	})
	for _, c := range exacts {
		if matchedOld[c.oi] || matchedNew[c.ni] {
			continue
		}
		matchedOld[c.oi] = true
		matchedNew[c.ni] = true
		if c.dist > shiftThreshold {
			sp.Shifts = append(sp.Shifts, ShiftAnnotation{
				Side: SideRight,
				BBox: newAssets[c.ni].BBox,
			})
		}
	}

	// Pass 2: Match spatially overlapping or nearby same-kind assets whose content or size changed -> IMG CHANGED.
	type changeCand struct {
		oi    int
		ni    int
		score float64
	}
	var changes []changeCand
	for i, oa := range oldAssets {
		if matchedOld[i] {
			continue
		}
		for j, na := range newAssets {
			if matchedNew[j] || oa.Kind != na.Kind {
				continue
			}
			iou := oa.BBox.IoU(na.BBox)
			dist := oa.BBox.DistanceTo(na.BBox)
			sameDigestResized := oa.VisualDigest == na.VisualDigest
			if iou >= 0.25 || dist <= 48.0 || sameDigestResized {
				score := iou*2.0 + 1.0/(1.0+dist/50.0)
				if sameDigestResized {
					score += 1.0
				}
				changes = append(changes, changeCand{oi: i, ni: j, score: score})
			}
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].score != changes[j].score {
			return changes[i].score > changes[j].score
		}
		if changes[i].oi != changes[j].oi {
			return changes[i].oi < changes[j].oi
		}
		return changes[i].ni < changes[j].ni
	})
	for _, c := range changes {
		if matchedOld[c.oi] || matchedNew[c.ni] {
			continue
		}
		matchedOld[c.oi] = true
		matchedNew[c.ni] = true
		lb := oldAssets[c.oi].BBox
		rb := newAssets[c.ni].BBox
		sp.AssetChanges = append(sp.AssetChanges, AssetAnnotation{
			Side:      SideBoth,
			LeftBBox:  &lb,
			RightBBox: &rb,
			Badge:     "IMG CHANGED",
		})
	}

	// Pass 3: Remaining unmatched assets are IMG REMOVED (left) or IMG ADDED (right).
	for i, oa := range oldAssets {
		if matchedOld[i] {
			continue
		}
		lb := oa.BBox
		sp.AssetChanges = append(sp.AssetChanges, AssetAnnotation{
			Side:     SideLeft,
			LeftBBox: &lb,
			Badge:    "IMG REMOVED",
		})
	}
	for j, na := range newAssets {
		if matchedNew[j] {
			continue
		}
		rb := na.BBox
		sp.AssetChanges = append(sp.AssetChanges, AssetAnnotation{
			Side:      SideRight,
			RightBBox: &rb,
			Badge:     "IMG ADDED",
		})
	}
}
