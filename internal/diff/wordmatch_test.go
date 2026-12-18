package diff

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestRepaginationMatrixBudget(t *testing.T) {
	for _, tc := range []struct {
		m, n int
		ok   bool
	}{{499, 499, true}, {500, 499, false}, {1, 124999, true}, {1, 125000, false}, {math.MaxInt, 2, false}, {2, math.MaxInt, false}} {
		if fitsMatrix(tc.m, tc.n) != tc.ok {
			t.Errorf("budget %dx%d", tc.m, tc.n)
		}
	}
}
func TestRepaginationMatchProgress(t *testing.T) {
	seq := func(s string) []token {
		var out []token
		for _, w := range strings.Fields(s) {
			out = append(out, token{key: w})
		}
		return out
	}
	repeated := strings.Repeat("a b c d ", 200)
	a := seq("old " + repeated + "left")
	b := seq(numbered(0, 1000) + " " + repeated + "right")
	t.Run("unrelated prefixes before distant repeats", func(t *testing.T) {
		left := seq(numbered(3000, 100) + " " + repeated + "left")
		for _, rev := range []bool{false, true} {
			x, y := left, b
			start, dest := 100, 1000
			if rev {
				x, y = y, x
				start, dest = dest, start
			}
			pairs := matchWords(x, y)
			if pairs[start] != dest || pairs[start+799] != dest+799 {
				t.Error("lost repeat after unmatched prefixes", pairs[start], pairs[start+799])
			}
		}
	})
	x := matchWords(a, b)
	if !slices.Equal(x, matchWords(a, b)) {
		t.Fatal("unstable alignment")
	}
	if x[0] != -1 || x[len(x)-1] != -1 {
		t.Fatal("matched unrelated edges")
	}
	for i := 1; i < len(x)-1; i++ {
		if x[i] != 999+i {
			t.Fatalf("lost distant match %d -> %d", i, x[i])
		}
	}
}
