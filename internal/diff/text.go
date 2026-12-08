package diff

import (
	"math"
	"sort"
	"unicode"

	"github.com/alberto-cerato/difolio/internal/model"
)

type flatBlock struct {
	block       model.TextBlock
	spreadIdx   int // 0-based index into aligned spreads
	pageNumber  int
	globalIndex int
}

type yAnchor struct {
	oldY float64
	newY float64
}

type blockMatch struct {
	oldIdx int
	newIdx int
}

// diffTextDocumentWide performs document-wide semantic text diffing across all aligned spreads,
// suppressing both intra-page and cross-page reflows of unchanged blocks and generating
// additions, deletions (with right-page hairline Y), two-tier macro/micro modifications,
// and optional shift annotations.
func diffTextDocumentWide(spreads []SpreadDiff, shiftThreshold float64) {
	var oldFlat []flatBlock
	var newFlat []flatBlock

	for sIdx := range spreads {
		sp := &spreads[sIdx]
		if sp.OldPage != nil {
			for _, b := range sp.OldPage.Blocks {
				oldFlat = append(oldFlat, flatBlock{
					block:       b,
					spreadIdx:   sIdx,
					pageNumber:  sp.OldPage.Number,
					globalIndex: len(oldFlat),
				})
			}
		}
		if sp.NewPage != nil {
			for _, b := range sp.NewPage.Blocks {
				newFlat = append(newFlat, flatBlock{
					block:       b,
					spreadIdx:   sIdx,
					pageNumber:  sp.NewPage.Number,
					globalIndex: len(newFlat),
				})
			}
		}
	}

	if len(oldFlat) == 0 && len(newFlat) == 0 {
		return
	}

	// Stage 1: Exact normalized-hash LCS across the entire document to anchor unchanged blocks.
	anchors := lcsBlockMatches(oldFlat, newFlat)

	// Record shifts for unchanged matched blocks and keep per-spread anchor coordinates
	// so deletions can interpolate target right-page hairline Y coordinates accurately.
	spreadAnchors := make([][]yAnchor, len(spreads))

	for _, m := range anchors {
		ob := oldFlat[m.oldIdx]
		nb := newFlat[m.newIdx]
		if ob.spreadIdx == nb.spreadIdx {
			spreadAnchors[ob.spreadIdx] = append(spreadAnchors[ob.spreadIdx], yAnchor{
				oldY: ob.block.BBox.Center().Y,
				newY: nb.block.BBox.Center().Y,
			})
		}

		movedAcrossPages := ob.pageNumber != nb.pageNumber
		movedCoords := ob.block.BBox.DistanceTo(nb.block.BBox) > shiftThreshold
		if movedAcrossPages || movedCoords {
			spreads[nb.spreadIdx].Shifts = append(spreads[nb.spreadIdx].Shifts, ShiftAnnotation{
				Side:             SideRight,
				BBox:             nb.block.BBox,
				CrossPage:        movedAcrossPages,
				SourcePageNumber: ob.pageNumber,
			})
		}
	}

	// Stage 2: Walk unmatched hunks between consecutive anchors.
	// Sentinel anchor at the end closes the final hunk.
	sentinel := append(anchors, blockMatch{oldIdx: len(oldFlat), newIdx: len(newFlat)})
	prevOld, prevNew := 0, 0

	type pendingBlock struct {
		spreadIdx int
		block     model.TextBlock
	}
	var pendingDeletions []pendingBlock
	var pendingAdditions []pendingBlock

	for _, anc := range sentinel {
		oldStart, oldEnd := prevOld, anc.oldIdx
		newStart, newEnd := prevNew, anc.newIdx
		prevOld, prevNew = anc.oldIdx+1, anc.newIdx+1

		if oldStart == oldEnd && newStart == newEnd {
			continue
		}

		// Pair similar blocks within the hunk as Modifications.
		hunkOld := oldFlat[oldStart:oldEnd]
		hunkNew := newFlat[newStart:newEnd]
		pairedOld, pairedNew, modPairs := pairSimilarBlocks(hunkOld, hunkNew)

		for _, mp := range modPairs {
			ob := hunkOld[mp.oldIdx]
			nb := hunkNew[mp.newIdx]
			mod := buildModification(ob.block, nb.block)

			if ob.spreadIdx == nb.spreadIdx {
				spreads[ob.spreadIdx].Modifications = append(spreads[ob.spreadIdx].Modifications, mod)
				spreadAnchors[ob.spreadIdx] = append(spreadAnchors[ob.spreadIdx], yAnchor{
					oldY: ob.block.BBox.Center().Y,
					newY: nb.block.BBox.Center().Y,
				})
			} else {
				// Modified block spanned across spreads: place left portion on old spread and right portion on new spread.
				if len(mod.LeftMacroBoxes) > 0 {
					spreads[ob.spreadIdx].Modifications = append(spreads[ob.spreadIdx].Modifications, ModificationAnnotation{
						LeftMacroBoxes:     mod.LeftMacroBoxes,
						LeftMarginSpan:     mod.LeftMarginSpan,
						LeftMicroDeletions: mod.LeftMicroDeletions,
					})
				}
				if len(mod.RightMacroBoxes) > 0 {
					spreads[nb.spreadIdx].Modifications = append(spreads[nb.spreadIdx].Modifications, ModificationAnnotation{
						RightMacroBoxes:     mod.RightMacroBoxes,
						RightMarginSpan:     mod.RightMarginSpan,
						RightMicroAdditions: mod.RightMicroAdditions,
					})
				}
			}
		}

		// Collect unpaired old/new blocks for Stage 2.5 same-spread reconciliation.
		for i, ob := range hunkOld {
			if pairedOld[i] {
				continue
			}
			pendingDeletions = append(pendingDeletions, pendingBlock{
				spreadIdx: ob.spreadIdx,
				block:     ob.block,
			})
		}
		for j, nb := range hunkNew {
			if pairedNew[j] {
				continue
			}
			pendingAdditions = append(pendingAdditions, pendingBlock{
				spreadIdx: nb.spreadIdx,
				block:     nb.block,
			})
		}
	}

	// Stage 2.5: Same-spread reconciliation pass.
	// If cross-chapter reorders split an aligned spread across monotonic LCS hunks,
	// reconcile remaining unpaired old/new blocks sitting side-by-side on the same spread.
	delBySpread := make(map[int][]int)
	for idx, d := range pendingDeletions {
		delBySpread[d.spreadIdx] = append(delBySpread[d.spreadIdx], idx)
	}
	addBySpread := make(map[int][]int)
	for idx, a := range pendingAdditions {
		addBySpread[a.spreadIdx] = append(addBySpread[a.spreadIdx], idx)
	}
	reconciledDel := make([]bool, len(pendingDeletions))
	reconciledAdd := make([]bool, len(pendingAdditions))

	for sIdx := range spreads {
		if spreads[sIdx].Kind != SpreadPaired {
			continue
		}
		dIdxs := delBySpread[sIdx]
		aIdxs := addBySpread[sIdx]
		if len(dIdxs) == 0 || len(aIdxs) == 0 {
			continue
		}
		subOld := make([]flatBlock, len(dIdxs))
		for i, di := range dIdxs {
			subOld[i] = flatBlock{block: pendingDeletions[di].block, spreadIdx: sIdx}
		}
		subNew := make([]flatBlock, len(aIdxs))
		for j, ai := range aIdxs {
			subNew[j] = flatBlock{block: pendingAdditions[ai].block, spreadIdx: sIdx}
		}
		_, _, pairs := pairSimilarBlocks(subOld, subNew)
		for _, mp := range pairs {
			di := dIdxs[mp.oldIdx]
			ai := aIdxs[mp.newIdx]
			reconciledDel[di] = true
			reconciledAdd[ai] = true
			ob := pendingDeletions[di].block
			nb := pendingAdditions[ai].block
			spreadAnchors[sIdx] = append(spreadAnchors[sIdx], yAnchor{
				oldY: ob.BBox.Center().Y,
				newY: nb.BBox.Center().Y,
			})
			if ob.NormalizedHash == nb.NormalizedHash {
				if ob.BBox.DistanceTo(nb.BBox) > shiftThreshold {
					spreads[sIdx].Shifts = append(spreads[sIdx].Shifts, ShiftAnnotation{
						Side: SideRight,
						BBox: nb.BBox,
					})
				}
				continue
			}
			spreads[sIdx].Modifications = append(spreads[sIdx].Modifications, buildModification(ob, nb))
		}
	}

	// Stage 3: Emit remaining Additions and Deletions (with interpolated right-page target Y).
	for idx, add := range pendingAdditions {
		if reconciledAdd[idx] {
			continue
		}
		boxes := blockLineBoxes(add.block)
		if len(boxes) == 0 {
			continue
		}
		spreads[add.spreadIdx].Additions = append(spreads[add.spreadIdx].Additions, RegionAnnotation{
			Boxes:      boxes,
			MarginSpan: model.YRange{MinY: add.block.BBox.Y, MaxY: add.block.BBox.Bottom()},
		})
	}
	for sIdx := range spreadAnchors {
		sort.Slice(spreadAnchors[sIdx], func(i, j int) bool {
			return spreadAnchors[sIdx][i].oldY < spreadAnchors[sIdx][j].oldY
		})
	}
	for idx, del := range pendingDeletions {
		if reconciledDel[idx] {
			continue
		}
		sp := &spreads[del.spreadIdx]
		boxes := blockLineBoxes(del.block)
		if len(boxes) == 0 {
			continue
		}
		ann := DeletionAnnotation{
			LeftBoxes:      boxes,
			LeftMarginSpan: model.YRange{MinY: del.block.BBox.Y, MaxY: del.block.BBox.Bottom()},
		}
		if sp.Kind == SpreadPaired && sp.OldPage != nil && sp.NewPage != nil {
			ann.HasRightTarget = true
			ann.RightTargetY = interpolateTargetY(del.block.BBox.Center().Y, sp.OldPage.Height, sp.NewPage.Height, spreadAnchors[del.spreadIdx])
		}
		sp.Deletions = append(sp.Deletions, ann)
	}
}

func lcsBlockMatches(oldFlat, newFlat []flatBlock) []blockMatch {
	// Extract hash sequences and find longest common subsequence.
	// Use patience-style unique anchoring first so large 200-page documents stay fast and linear.
	return patienceBlockLCS(oldFlat, newFlat, 0, len(oldFlat), 0, len(newFlat))
}

// isGlobalAnchorEligible reports whether a block has enough substantial prose content
// to safely act as a cross-spread global LCS anchor. Short blocks (such as 1-digit page
// numbers like "3", running headers, or brief titles) may only exact-match on the same
// aligned spread so they never trap body paragraphs on different spreads in separate hunks.
func isGlobalAnchorEligible(b model.TextBlock) bool {
	words := b.Words()
	if len(words) < 5 {
		return false
	}
	for _, r := range b.Text {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func blocksEqualForGlobalLCS(a, b flatBlock) bool {
	if a.block.NormalizedHash != b.block.NormalizedHash {
		return false
	}
	if a.spreadIdx == b.spreadIdx {
		return true
	}
	return isGlobalAnchorEligible(a.block)
}

func patienceBlockLCS(oldFlat, newFlat []flatBlock, oLo, oHi, nLo, nHi int) []blockMatch {
	if oLo >= oHi || nLo >= nHi {
		return nil
	}

	// Trim matching prefix and suffix blocks quickly.
	var prefix []blockMatch
	for oLo < oHi && nLo < nHi && blocksEqualForGlobalLCS(oldFlat[oLo], newFlat[nLo]) {
		prefix = append(prefix, blockMatch{oldIdx: oLo, newIdx: nLo})
		oLo++
		nLo++
	}
	var suffix []blockMatch
	for oLo < oHi && nLo < nHi && blocksEqualForGlobalLCS(oldFlat[oHi-1], newFlat[nHi-1]) {
		suffix = append(suffix, blockMatch{oldIdx: oHi - 1, newIdx: nHi - 1})
		oHi--
		nHi--
	}
	for l, r := 0, len(suffix)-1; l < r; l, r = l+1, r-1 {
		suffix[l], suffix[r] = suffix[r], suffix[l]
	}

	if oLo >= oHi || nLo >= nHi {
		return append(prefix, suffix...)
	}

	// Find blocks unique in both slices and compute LIS on their positions.
	oldCount := make(map[string]int, oHi-oLo)
	oldPos := make(map[string]int, oHi-oLo)
	for i := oLo; i < oHi; i++ {
		h := oldFlat[i].block.NormalizedHash
		oldCount[h]++
		oldPos[h] = i
	}
	newCount := make(map[string]int, nHi-nLo)
	newPos := make(map[string]int, nHi-nLo)
	for j := nLo; j < nHi; j++ {
		h := newFlat[j].block.NormalizedHash
		newCount[h]++
		newPos[h] = j
	}

	var uniques []blockMatch
	for i := oLo; i < oHi; i++ {
		h := oldFlat[i].block.NormalizedHash
		if oldCount[h] == 1 && newCount[h] == 1 {
			nj := newPos[h]
			if blocksEqualForGlobalLCS(oldFlat[i], newFlat[nj]) {
				uniques = append(uniques, blockMatch{oldIdx: i, newIdx: nj})
			}
		}
	}

	var mid []blockMatch
	if len(uniques) > 0 {
		lis := heaviestIncreasingMatches(uniques, oldFlat)
		curO, curN := oLo, nLo
		for _, m := range lis {
			mid = append(mid, patienceBlockLCS(oldFlat, newFlat, curO, m.oldIdx, curN, m.newIdx)...)
			mid = append(mid, m)
			curO = m.oldIdx + 1
			curN = m.newIdx + 1
		}
		mid = append(mid, patienceBlockLCS(oldFlat, newFlat, curO, oHi, curN, nHi)...)
	} else {
		// Fall back to bounded DP LCS for repeated-hash slices.
		mid = dpBlockLCS(oldFlat, newFlat, oLo, oHi, nLo, nHi)
	}

	out := make([]blockMatch, 0, len(prefix)+len(mid)+len(suffix))
	out = append(out, prefix...)
	out = append(out, mid...)
	out = append(out, suffix...)
	return out
}

func blockAnchorWeight(b model.TextBlock) int {
	w := 0
	inWord := false
	for _, r := range b.Text {
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			inWord = true
			w++
		}
	}
	if w < 1 {
		return 1
	}
	return w
}

// heaviestIncreasingMatches selects the maximum word-weight strictly increasing subsequence
// of unique block anchors so multi-word reflowed paragraphs are never outvoted by single-token
// page numbers or footers. Falls back to O(n log n) unweighted LIS for very large inputs.
func heaviestIncreasingMatches(items []blockMatch, oldFlat []flatBlock) []blockMatch {
	n := len(items)
	if n == 0 {
		return nil
	}
	if n > 2000 {
		return longestIncreasingMatches(items)
	}
	best := make([]int, n)
	prev := make([]int, n)
	bestEnd := 0
	for i, it := range items {
		w := blockAnchorWeight(oldFlat[it.oldIdx].block)
		best[i] = w
		prev[i] = -1
		for j := 0; j < i; j++ {
			if items[j].newIdx < it.newIdx && best[j]+w > best[i] {
				best[i] = best[j] + w
				prev[i] = j
			}
		}
		if best[i] > best[bestEnd] {
			bestEnd = i
		}
	}
	var rev []blockMatch
	for cur := bestEnd; cur != -1; cur = prev[cur] {
		rev = append(rev, items[cur])
	}
	for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
		rev[l], rev[r] = rev[r], rev[l]
	}
	return rev
}

func longestIncreasingMatches(items []blockMatch) []blockMatch {
	n := len(items)
	if n == 0 {
		return nil
	}
	tails := make([]int, 0, n) // indices into items
	prev := make([]int, n)
	for i := range prev {
		prev[i] = -1
	}

	for i, it := range items {
		pos := sort.Search(len(tails), func(k int) bool {
			return items[tails[k]].newIdx >= it.newIdx
		})
		if pos > 0 {
			prev[i] = tails[pos-1]
		}
		if pos == len(tails) {
			tails = append(tails, i)
		} else {
			tails[pos] = i
		}
	}

	res := make([]blockMatch, len(tails))
	idx := tails[len(tails)-1]
	for k := len(tails) - 1; k >= 0; k-- {
		res[k] = items[idx]
		idx = prev[idx]
	}
	return res
}

func dpBlockLCS(oldFlat, newFlat []flatBlock, oLo, oHi, nLo, nHi int) []blockMatch {
	m := oHi - oLo
	n := nHi - nLo
	// Guard against quadratic blowup on huge identical-repeated hunks.
	if m*n > 250000 {
		return greedyBlockMatches(oldFlat, newFlat, oLo, oHi, nLo, nHi)
	}
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		w := blockAnchorWeight(oldFlat[oLo+i].block)
		for j := n - 1; j >= 0; j-- {
			best := dp[i+1][j]
			if dp[i][j+1] > best {
				best = dp[i][j+1]
			}
			if blocksEqualForGlobalLCS(oldFlat[oLo+i], newFlat[nLo+j]) {
				if take := dp[i+1][j+1] + w; take > best {
					best = take
				}
			}
			dp[i][j] = best
		}
	}
	var out []blockMatch
	i, j := 0, 0
	for i < m && j < n {
		w := blockAnchorWeight(oldFlat[oLo+i].block)
		if blocksEqualForGlobalLCS(oldFlat[oLo+i], newFlat[nLo+j]) && dp[i][j] == dp[i+1][j+1]+w {
			out = append(out, blockMatch{oldIdx: oLo + i, newIdx: nLo + j})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			i++
		} else {
			j++
		}
	}
	return out
}

func greedyBlockMatches(oldFlat, newFlat []flatBlock, oLo, oHi, nLo, nHi int) []blockMatch {
	var out []blockMatch
	nextNew := make(map[string][]int)
	for j := nLo; j < nHi; j++ {
		h := newFlat[j].block.NormalizedHash
		nextNew[h] = append(nextNew[h], j)
	}
	curN := nLo
	for i := oLo; i < oHi; i++ {
		list := nextNew[oldFlat[i].block.NormalizedHash]
		for len(list) > 0 && (list[0] < curN || !blocksEqualForGlobalLCS(oldFlat[i], newFlat[list[0]])) {
			list = list[1:]
		}
		nextNew[oldFlat[i].block.NormalizedHash] = list
		if len(list) > 0 {
			out = append(out, blockMatch{oldIdx: i, newIdx: list[0]})
			curN = list[0] + 1
			nextNew[oldFlat[i].block.NormalizedHash] = list[1:]
		}
	}
	return out
}

func pairSimilarBlocks(hunkOld, hunkNew []flatBlock) ([]bool, []bool, []blockMatch) {
	pairedOld := make([]bool, len(hunkOld))
	pairedNew := make([]bool, len(hunkNew))
	if len(hunkOld) == 0 || len(hunkNew) == 0 {
		return pairedOld, pairedNew, nil
	}

	type cand struct {
		oi    int
		ni    int
		score float64
	}
	var cands []cand
	for i, ob := range hunkOld {
		oWords := blockWordMultiset(ob.block)
		oCount := len(ob.block.Words())
		for j, nb := range hunkNew {
			if ob.spreadIdx != nb.spreadIdx && (!isGlobalAnchorEligible(ob.block) || !isGlobalAnchorEligible(nb.block)) {
				continue
			}
			nWords := blockWordMultiset(nb.block)
			nCount := len(nb.block.Words())
			sim := multisetDice(oWords, oCount, nWords, nCount)
			if sim < 0.35 {
				continue
			}
			// Prefer pairing blocks on the same spread when similarities tie.
			if ob.spreadIdx == nb.spreadIdx {
				sim += 0.05
			}
			cands = append(cands, cand{oi: i, ni: j, score: sim})
		}
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		if cands[i].oi != cands[j].oi {
			return cands[i].oi < cands[j].oi
		}
		return cands[i].ni < cands[j].ni
	})

	var pairs []blockMatch
	for _, c := range cands {
		if pairedOld[c.oi] || pairedNew[c.ni] {
			continue
		}
		pairedOld[c.oi] = true
		pairedNew[c.ni] = true
		pairs = append(pairs, blockMatch{oldIdx: c.oi, newIdx: c.ni})
	}
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].oldIdx < pairs[j].oldIdx
	})
	return pairedOld, pairedNew, pairs
}

func blockWordMultiset(b model.TextBlock) map[string]int {
	m := make(map[string]int)
	for _, ln := range b.Lines {
		for _, w := range ln.Words {
			if w.Normalized != "" {
				m[w.Normalized]++
			}
		}
	}
	return m
}

// buildModification creates a two-tier Macro + Micro ModificationAnnotation for a paired
// old/new TextBlock using word-level LCS diffing.
func buildModification(oldBlock, newBlock model.TextBlock) ModificationAnnotation {
	type indexedWord struct {
		word    model.Word
		lineIdx int
	}
	var oldWords, newWords []indexedWord
	for li, ln := range oldBlock.Lines {
		for _, w := range ln.Words {
			oldWords = append(oldWords, indexedWord{word: w, lineIdx: li})
		}
	}
	for li, ln := range newBlock.Lines {
		for _, w := range ln.Words {
			newWords = append(newWords, indexedWord{word: w, lineIdx: li})
		}
	}

	matchedOld, matchedNew := wordLCSFlags(oldWords, newWords)

	affectedOldLines := make(map[int]bool)
	var leftMicro []model.Rect
	for i, iw := range oldWords {
		if !matchedOld[i] {
			affectedOldLines[iw.lineIdx] = true
			if !iw.word.BBox.IsEmpty() {
				leftMicro = append(leftMicro, iw.word.BBox)
			}
		}
	}

	affectedNewLines := make(map[int]bool)
	var rightMicro []model.Rect
	for j, iw := range newWords {
		if !matchedNew[j] {
			affectedNewLines[iw.lineIdx] = true
			if !iw.word.BBox.IsEmpty() {
				rightMicro = append(rightMicro, iw.word.BBox)
			}
		}
	}

	// Ensure at least one macro line is highlighted on both sides when one side only inserted/deleted words.
	if len(affectedOldLines) == 0 && len(oldBlock.Lines) > 0 {
		for li := range oldBlock.Lines {
			affectedOldLines[li] = true
		}
	}
	if len(affectedNewLines) == 0 && len(newBlock.Lines) > 0 {
		for li := range newBlock.Lines {
			affectedNewLines[li] = true
		}
	}

	var leftMacro []model.Rect
	var leftSpan model.Rect
	for li, ln := range oldBlock.Lines {
		if affectedOldLines[li] && !ln.BBox.IsEmpty() {
			leftMacro = append(leftMacro, ln.BBox)
			leftSpan = leftSpan.Union(ln.BBox)
		}
	}
	var rightMacro []model.Rect
	var rightSpan model.Rect
	for li, ln := range newBlock.Lines {
		if affectedNewLines[li] && !ln.BBox.IsEmpty() {
			rightMacro = append(rightMacro, ln.BBox)
			rightSpan = rightSpan.Union(ln.BBox)
		}
	}

	return ModificationAnnotation{
		LeftMacroBoxes:      leftMacro,
		RightMacroBoxes:     rightMacro,
		LeftMarginSpan:      model.YRange{MinY: leftSpan.Y, MaxY: leftSpan.Bottom()},
		RightMarginSpan:     model.YRange{MinY: rightSpan.Y, MaxY: rightSpan.Bottom()},
		LeftMicroDeletions:  leftMicro,
		RightMicroAdditions: rightMicro,
	}
}

func wordLCSFlags[T interface {
	~struct {
		word    model.Word
		lineIdx int
	}
}](oldWords, newWords []T) ([]bool, []bool) {
	m := len(oldWords)
	n := len(newWords)
	matchedOld := make([]bool, m)
	matchedNew := make([]bool, n)
	if m == 0 || n == 0 {
		return matchedOld, matchedNew
	}

	type iw = struct {
		word    model.Word
		lineIdx int
	}

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		ow := iw(oldWords[i]).word.Normalized
		for j := n - 1; j >= 0; j-- {
			if ow == iw(newWords[j]).word.Normalized {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	i, j := 0, 0
	for i < m && j < n {
		if iw(oldWords[i]).word.Normalized == iw(newWords[j]).word.Normalized {
			matchedOld[i] = true
			matchedNew[j] = true
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			i++
		} else {
			j++
		}
	}
	return matchedOld, matchedNew
}

func blockLineBoxes(b model.TextBlock) []model.Rect {
	boxes := make([]model.Rect, 0, len(b.Lines))
	for _, ln := range b.Lines {
		if !ln.BBox.IsEmpty() {
			boxes = append(boxes, ln.BBox)
		}
	}
	if len(boxes) == 0 && !b.BBox.IsEmpty() {
		boxes = append(boxes, b.BBox)
	}
	return boxes
}

func interpolateTargetY(oldY, oldH, newH float64, anchors []yAnchor) float64 {
	clamp := func(y float64) float64 {
		if newH <= 0 {
			return math.Max(y, 0)
		}
		margin := math.Min(16.0, newH/4.0)
		if y < margin {
			return margin
		}
		if y > newH-margin {
			return newH - margin
		}
		return y
	}

	if len(anchors) == 0 {
		if oldH > 0 && newH > 0 {
			return clamp(oldY * (newH / oldH))
		}
		return clamp(oldY)
	}

	// Find bracketing anchors above and below oldY.
	var above, below *yAnchor
	for i := range anchors {
		if anchors[i].oldY <= oldY {
			above = &anchors[i]
		} else {
			below = &anchors[i]
			break
		}
	}

	switch {
	case above != nil && below != nil && below.oldY > above.oldY:
		t := (oldY - above.oldY) / (below.oldY - above.oldY)
		return clamp(above.newY + t*(below.newY-above.newY))
	case above != nil:
		return clamp(above.newY + (oldY - above.oldY))
	case below != nil:
		return clamp(below.newY - (below.oldY - oldY))
	default:
		return clamp(oldY)
	}
}
