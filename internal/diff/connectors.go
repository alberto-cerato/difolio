package diff

import "math"

// buildSpreadConnectors computes same-spread gutter connector endpoints linking
// corresponding modified, deleted, added, and changed-asset blocks across the central gutter.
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

	for _, mod := range sp.Modifications {
		if mod.LeftMarginSpan.IsEmpty() || mod.RightMarginSpan.IsEmpty() {
			continue
		}
		sp.Connectors = append(sp.Connectors, GutterConnector{
			LeftY:  clampY(mod.LeftMarginSpan.Mid(), sp.OldPage.Height),
			RightY: clampY(mod.RightMarginSpan.Mid(), sp.NewPage.Height),
			Kind:   ChangeModification,
		})
	}

	for _, del := range sp.Deletions {
		if !del.HasRightTarget || del.LeftMarginSpan.IsEmpty() {
			continue
		}
		sp.Connectors = append(sp.Connectors, GutterConnector{
			LeftY:  clampY(del.LeftMarginSpan.Mid(), sp.OldPage.Height),
			RightY: clampY(del.RightTargetY, sp.NewPage.Height),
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
		sp.Connectors = append(sp.Connectors, GutterConnector{
			LeftY:  ly,
			RightY: ry,
			Kind:   ChangeAddition,
		})
	}

	for _, ac := range sp.AssetChanges {
		if ac.LeftBBox != nil && ac.RightBBox != nil {
			sp.Connectors = append(sp.Connectors, GutterConnector{
				LeftY:  clampY(ac.LeftBBox.Center().Y, sp.OldPage.Height),
				RightY: clampY(ac.RightBBox.Center().Y, sp.NewPage.Height),
				Kind:   ChangeAssetChanged,
			})
		}
	}
}
