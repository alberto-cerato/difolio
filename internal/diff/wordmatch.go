package diff

import (
	"sort"
)

const wordMatrixCells = 250000

func fitsMatrix(m, n int) bool {
	// Check before adding the sentinel row/column or multiplying dimensions.
	return m < wordMatrixCells && n < wordMatrixCells && m+1 <= wordMatrixCells/(n+1)
}

type wordAnchor struct{ old, new, size int }

// matchWords returns a monotone, one-use correspondence. -1 denotes a residual.
func matchWords(a, b []token) []int {
	pairs := make([]int, len(a))
	for i := range pairs {
		pairs[i] = -1
	}
	alignInterval(a, b, pairs, 0, 0)
	return pairs
}

// Each recursion consumes one anchor strategy, so even an adversarial set of
// phrases cannot produce a document-depth stack or a document-wide matrix.
func alignInterval(a, b []token, pairs []int, offset, stage int) {
	for len(a) > 0 && len(b) > 0 && a[0].key == b[0].key {
		pairs[0] = offset
		a, b, pairs = a[1:], b[1:], pairs[1:]
		offset++
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1].key == b[len(b)-1].key {
		pairs[len(a)-1] = offset + len(b) - 1
		a, b, pairs = a[:len(a)-1], b[:len(b)-1], pairs[:len(a)-1]
	}
	if len(a) == 0 || len(b) == 0 {
		return
	}
	// A zero length requests whole blocks. Longer contexts disambiguate
	// repetitive text when no short phrase is unique in the remaining gap.
	sizes := [...]int{0, 5, 3, 16, 32, 64}
	for ; stage < len(sizes); stage++ {
		if stage > 0 && fitsMatrix(len(a), len(b)) {
			break
		}
		anchors := uniqueAnchors(a, b, sizes[stage])
		if len(anchors) == 0 {
			continue
		}
		i, j := 0, 0
		for _, p := range anchors {
			alignInterval(a[i:p.old], b[j:p.new], pairs[i:p.old], offset+j, stage+1)
			for k := range p.size {
				pairs[p.old+k] = offset + p.new + k
			}
			i, j = p.old+p.size, p.new+p.size
		}
		alignInterval(a[i:], b[j:], pairs[i:], offset+j, stage+1)
		return
	}
	if fitsMatrix(len(a), len(b)) {
		localLCS(a, b, pairs, offset)
		return
	}
	matchRepeated(a, b, pairs, offset)
}

// Fingerprints are candidate keys only. Literal verification below makes
// collisions harmless. Keep one position per key, never every pair of hits.
func phrasePositions(words []token, size int) map[uint64]int {
	pos := make(map[uint64]int)
	for i := 0; i+size <= len(words); i++ {
		var key uint64
		for _, w := range words[i : i+size] {
			for j := 0; j < len(w.key); j++ {
				key = key*1099511628211 + uint64(w.key[j]) + 1
			}
			key *= 1099511628211
		}
		if _, ok := pos[key]; ok {
			pos[key] = -1
		} else {
			pos[key] = i
		}
	}
	return pos
}

func blockPositions(words []token) map[string]wordAnchor {
	pos := make(map[string]wordAnchor)
	for i := 0; i < len(words); {
		if len(words[i].parts) == 0 {
			return nil
		}
		block := words[i].first().block
		j := i + 1
		for j < len(words) && words[j].first().block == block {
			j++
		}
		if j-i >= 5 && block.NormalizedHash != "" {
			key := block.NormalizedHash
			if _, exists := pos[key]; exists {
				pos[key] = wordAnchor{old: -1}
			} else {
				pos[key] = wordAnchor{old: i, size: j - i}
			}
		}
		i = j
	}
	return pos
}

func uniqueAnchors(a, b []token, size int) []wordAnchor {
	var candidates []wordAnchor
	add := func(i, j, n int) {
		if i < 0 || j < 0 {
			return
		}
		for k := range n {
			if a[i+k].key != b[j+k].key {
				return
			}
		}
		candidates = append(candidates, wordAnchor{i, j, n})
	}
	if size == 0 {
		old, newPos := blockPositions(a), blockPositions(b)
		for key, x := range old {
			if y, ok := newPos[key]; ok && x.size == y.size {
				add(x.old, y.old, x.size)
			}
		}
	} else {
		old, newPos := phrasePositions(a, size), phrasePositions(b, size)
		for key, x := range old {
			if y, ok := newPos[key]; ok {
				add(x, y, size)
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	// Restore source order before computing a longest increasing subsequence.
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].old < candidates[j].old })
	prev := make([]int, len(candidates))
	var tails []int
	for i, c := range candidates {
		k := sort.Search(len(tails), func(k int) bool { return candidates[tails[k]].new >= c.new })
		prev[i] = -1
		if k > 0 {
			prev[i] = tails[k-1]
		}
		if k == len(tails) {
			tails = append(tails, i)
		} else {
			tails[k] = i
		}
	}
	for k, i := len(tails)-1, tails[len(tails)-1]; k >= 0; k-- {
		tails[k] = i
		i = prev[i]
	}
	var out []wordAnchor
	for _, i := range tails {
		c := candidates[i]
		if len(out) > 0 {
			last := out[len(out)-1]
			if c.old < last.old+last.size || c.new < last.new+last.size {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func localLCS(a, b []token, pairs []int, offset int) {
	width := len(b) + 1
	dp := make([]int, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			k := i*width + j
			if a[i].key == b[j].key {
				dp[k] = 1 + dp[k+width+1]
			} else {
				dp[k] = max(dp[k+width], dp[k+1])
			}
		}
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		k := i*width + j
		if a[i].key == b[j].key {
			pairs[i] = offset + j
			i++
			j++
		} else if dp[k+width] >= dp[k+1] {
			i++
		} else {
			j++
		}
	}
}

// When even long phrases repeat, look for the nearest confirmed continuation
// from either frontier. Position lists avoid walking past a distant insertion
// just because the next 64 words on one side don't occur on the other.
func matchRepeated(a, b []token, pairs []int, offset int) {
	positions := func(words []token) map[string][]int {
		p := make(map[string][]int)
		for i, w := range words {
			p[w.key] = append(p[w.key], i)
		}
		return p
	}
	ap, bp := positions(a), positions(b)
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if a[i].key == b[j].key {
			pairs[i] = offset + j
			i++
			j++
			continue
		}
		bestI, bestJ := len(a), len(b)
		for k := 0; k < 64 && k < (bestI-i)+(bestJ-j); k++ {
			if i+k < len(a) {
				list := bp[a[i+k].key]
				p := sort.SearchInts(list, j)
				if p < len(list) && k+list[p]-j < (bestI-i)+(bestJ-j) {
					bestI, bestJ = i+k, list[p]
				}
			}
			if j+k < len(b) {
				list := ap[b[j+k].key]
				p := sort.SearchInts(list, i)
				if p < len(list) && k+list[p]-i < (bestI-i)+(bestJ-j) {
					bestI, bestJ = list[p], j+k
				}
			}
		}
		if bestI == len(a) {
			i += 64
			j += 64
		} else {
			i, j = bestI, bestJ
		}
	}
}
