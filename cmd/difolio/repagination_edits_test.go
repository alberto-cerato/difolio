package main

import (
	"fmt"
	"github.com/alberto-cerato/difolio/internal/testpdf"
	"slices"
	"strings"
	"testing"
)

func TestEndToEnd_RepaginationEdits(t *testing.T) {
	opts := []string{"--palette", "colorblind", "--show-shifts", "--show-connectors"}
	a, b := testpdf.FiveEdits(false), testpdf.FiveEdits(true)
	for range 2 {
		for _, args := range [][]string{nil, opts} {
			streams, links := runComparison(t, a, b, args...)
			if !slices.Equal(links, []int{2}) || strings.Count(streams[1], "/GSAddFill") != 5 || strings.Count(streams[1], "/GSDelFill") != 5 {
				t.Fatal(links, streams[1])
			}
		}
		a, b = b, a
	}
	a, b = testpdf.PaginationCascade(false), testpdf.PaginationCascade(true)
	args := append(opts, "--pages", "2,5-6,11,16")
	streams, links := runComparison(t, a, b, args...)
	plain, _ := runComparison(t, a, b, append(args, "--no-summary")...)
	if !slices.Equal(plain, streams[1:]) || !slices.Equal(links, []int{2, 3, 5, 6}) || len(streams) != 6 {
		t.Fatal(links)
	}
	a, b = testpdf.OverflowPair(true, false)
	full, _ := runComparison(t, a, b)
	sub, links := runComparison(t, a, b, "--pages", "2")
	if !slices.Equal(links, []int{2}) || sub[1] != full[2] || !strings.Contains(sub[0], "Spread 2 ") || strings.Contains(sub[0], "Spread 1 ") || !strings.Contains(sub[0], "~1 mod") {
		t.Fatal(links)
	}
	// Force summary pagination with a noncontiguous selection. Check the real
	// PDF indirect references rather than inferring destinations from labels.
	var selected []string
	for i := range 55 {
		for _, doc := range []*testpdf.DocumentSpec{&a, &b} {
			word := "before"
			if doc == &b {
				word = "after"
			}
			doc.Pages = append(doc.Pages, testpdf.PageSpec{Texts: []testpdf.TextItem{{X: 72, Y: 100, FontSize: 12, Text: fmt.Sprintf("Survey %d reports %s result %d.", i, word, i)}}})
		}
		if i%4 != 0 {
			selected = append(selected, fmt.Sprint(i+3))
		}
	}
	selected = append([]string{"2"}, selected...)
	streams, links = runComparison(t, a, b, "--pages", strings.Join(selected, ","))
	covers := len(streams) - len(selected)
	if covers < 2 || len(links) != len(selected) {
		t.Fatal(covers, links)
	}
	for i, to := range links {
		if to != covers+i+1 {
			t.Fatal(i, to)
		}
	}
}
