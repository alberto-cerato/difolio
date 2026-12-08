// Package diff performs content-aware page alignment, document-wide semantic text diffing,
// visual-asset diffing, and gutter connector calculation.
package diff

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/alberto-cerato/difolio/internal/model"
)

type pagePair struct {
	kind    SpreadKind
	oldPage *model.Page
	newPage *model.Page
}

// alignPages performs weighted Needleman-Wunsch sequence alignment between oldPages and newPages.
// It isolates mid-document or trailing insertions/deletions with placeholder spreads while
// keeping edited pages in corresponding slots paired side-by-side.
func alignPages(oldPages, newPages []model.Page) []pagePair {
	m := len(oldPages)
	n := len(newPages)
	if m == 0 && n == 0 {
		return nil
	}

	const gapPenalty = -0.15

	// Precompute per-page token multisets and asset digests once.
	oldSigs := make([]pageSignature, m)
	for i := range oldPages {
		oldSigs[i] = buildPageSignature(oldPages[i])
	}
	newSigs := make([]pageSignature, n)
	for j := range newPages {
		newSigs[j] = buildPageSignature(newPages[j])
	}

	// Rolling 2-row DP score vectors + compact flat uint8 move table keeps
	// alignment memory O(n + m*n bytes) even on 500+ page books.
	cols := n + 1
	prevDP := make([]float64, cols)
	curDP := make([]float64, cols)
	move := make([]uint8, (m+1)*cols) // 0=diag (pair), 1=up (delete old), 2=left (add new)

	for j := 1; j <= n; j++ {
		prevDP[j] = float64(j) * gapPenalty
		move[j] = 2
	}

	for i := 1; i <= m; i++ {
		rowOff := i * cols
		curDP[0] = float64(i) * gapPenalty
		move[rowOff] = 1
		for j := 1; j <= n; j++ {
			sim := pageSimilarity(oldSigs[i-1], newSigs[j-1])
			// Tiny positional tie-breaker so identical repeated pages align monotonically.
			posBonus := 1e-6 * (1.0 - math.Abs(float64(i)/float64(m)-float64(j)/float64(n)))
			diag := prevDP[j-1] + sim + posBonus
			del := prevDP[j] + gapPenalty
			add := curDP[j-1] + gapPenalty

			best := diag
			dir := uint8(0)
			if del > best+1e-9 {
				best = del
				dir = 1
			}
			if add > best+1e-9 {
				best = add
				dir = 2
			}
			curDP[j] = best
			move[rowOff+j] = dir
		}
		prevDP, curDP = curDP, prevDP
	}

	// Backtrack from (m, n) to (0, 0).
	var rev []pagePair
	i, j := m, n
	for i > 0 || j > 0 {
		switch move[i*cols+j] {
		case 0:
			op := oldPages[i-1]
			np := newPages[j-1]
			rev = append(rev, pagePair{
				kind:    SpreadPaired,
				oldPage: &op,
				newPage: &np,
			})
			i--
			j--
		case 1:
			op := oldPages[i-1]
			rev = append(rev, pagePair{
				kind:    SpreadPageDeleted,
				oldPage: &op,
			})
			i--
		default:
			np := newPages[j-1]
			rev = append(rev, pagePair{
				kind:    SpreadPageAdded,
				newPage: &np,
			})
			j--
		}
	}

	// Reverse into forward order.
	for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
		rev[l], rev[r] = rev[r], rev[l]
	}
	return rev
}

type pageSignature struct {
	words        map[string]int
	wordCount    int
	headings     map[string]int
	headingCount int
	assets       map[string]int
	assetCount   int
}

func buildPageSignature(p model.Page) pageSignature {
	sig := pageSignature{
		words:    make(map[string]int),
		headings: make(map[string]int),
		assets:   make(map[string]int),
	}

	medianFS := pageMedianFontSize(p)
	headingThreshold := medianFS * 1.15

	for _, b := range p.Blocks {
		for _, ln := range b.Lines {
			isHeading := medianFS > 0 && ln.FontSize >= headingThreshold
			for _, w := range ln.Words {
				if w.Normalized == "" {
					continue
				}
				sig.words[w.Normalized]++
				sig.wordCount++
				if isHeading {
					hw := normalizeHeadingWord(w.Normalized)
					if hw != "" {
						sig.headings[hw]++
						sig.headingCount++
					}
				}
			}
		}
	}
	for _, a := range p.Assets {
		if a.VisualDigest == "" {
			continue
		}
		sig.assets[a.VisualDigest]++
		sig.assetCount++
	}
	return sig
}

func pageMedianFontSize(p model.Page) float64 {
	var sizes []float64
	for _, b := range p.Blocks {
		for _, ln := range b.Lines {
			if ln.FontSize > 0 {
				sizes = append(sizes, ln.FontSize)
			}
		}
	}
	if len(sizes) == 0 {
		return 0
	}
	sort.Float64s(sizes)
	return sizes[len(sizes)/2]
}

// normalizeHeadingWord lowercases heading tokens and strips pure section numbers (e.g. "1.2")
// so renumbered headings like "1.1 Digital Forensics" and "2.1 Digital Forensics" still match.
func normalizeHeadingWord(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	hasLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return ""
	}
	return s
}

func pageSimilarity(a, b pageSignature) float64 {
	hasTextA, hasTextB := a.wordCount > 0, b.wordCount > 0
	hasAssetA, hasAssetB := a.assetCount > 0, b.assetCount > 0

	if !hasTextA && !hasTextB && !hasAssetA && !hasAssetB {
		return 1.0
	}

	textSim := 0.0
	if hasTextA || hasTextB {
		textSim = multisetDice(a.words, a.wordCount, b.words, b.wordCount)
	}
	assetSim := 0.0
	if hasAssetA || hasAssetB {
		assetSim = multisetDice(a.assets, a.assetCount, b.assets, b.assetCount)
	}

	var base float64
	switch {
	case (hasTextA || hasTextB) && (hasAssetA || hasAssetB):
		base = 0.75*textSim + 0.25*assetSim
	case hasTextA || hasTextB:
		base = textSim
	default:
		base = assetSim
	}

	// Mild heading boost: pages sharing larger-font chapter/section headings get a bounded
	// bonus (+0.15 * headingDice) so partially rewritten chapters stay anchored by heading
	// without overriding pages where the majority of body content genuinely moved elsewhere.
	if a.headingCount > 0 && b.headingCount > 0 {
		headingSim := multisetDice(a.headings, a.headingCount, b.headings, b.headingCount)
		base = math.Min(1.0, base+0.15*headingSim)
	}
	return base
}

func multisetDice(a map[string]int, countA int, b map[string]int, countB int) float64 {
	if countA+countB == 0 {
		return 1.0
	}
	inter := 0
	if len(a) > len(b) {
		a, b = b, a
	}
	for k, ca := range a {
		if cb, ok := b[k]; ok {
			if ca < cb {
				inter += ca
			} else {
				inter += cb
			}
		}
	}
	return 2.0 * float64(inter) / float64(countA+countB)
}
