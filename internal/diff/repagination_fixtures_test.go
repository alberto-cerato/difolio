package diff

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alberto-cerato/difolio/internal/model"
)

// Each string is a block, with newlines separating physical lines.
func partition(pages ...[]string) model.Document {
	var d model.Document
	for i, parts := range pages {
		var blocks []model.TextBlock
		for j, part := range parts {
			blocks = append(blocks, makeBlock("fixture", i+1, j, 110+float64(j)*40, strings.Split(part, "\n")...))
		}
		d.Pages = append(d.Pages, makePage(i+1, blocks))
	}
	return d
}

func numbered(start, n int) string {
	words := make([]string, n)
	for i := range words {
		words[i] = fmt.Sprintf("word%d", start+i)
	}
	return strings.Join(words, " ")
}

func compareBoth(t *testing.T, a, b model.Document, check func(*testing.T, DiffResult, bool)) {
	t.Helper()
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%t", reverse), func(t *testing.T) {
			t.Helper()
			old, newDoc := a, b
			if reverse {
				old, newDoc = b, a
			}
			result, err := Compare(old, newDoc, Options{Now: fixedTime})
			if err != nil {
				t.Fatal(err)
			}
			check(t, result, reverse)
		})
	}
}
