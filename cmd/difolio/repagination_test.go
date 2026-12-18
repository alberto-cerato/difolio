package main

import (
	"bytes"
	"fmt"
	"github.com/alberto-cerato/difolio/internal/cli"
	"github.com/alberto-cerato/difolio/internal/testpdf"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// runComparison reads the actual page streams and resolves internal link targets
// to output ordinals, independently of the diff's summary model.
func runComparison(t *testing.T, old, newDoc testpdf.DocumentSpec, opts ...string) ([]string, []int) {
	t.Helper()
	dir := t.TempDir()
	a, err := testpdf.WriteFile(dir, "old.pdf", old)
	if err != nil {
		t.Fatal(err)
	}
	b, err := testpdf.WriteFile(dir, "new.pdf", newDoc)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "report.pdf")
	var log bytes.Buffer
	if code := cli.RunWithClock(t.Context(), append([]string{a, b, "-o", out}, opts...), &log, &log, fixedClock); code != 0 {
		t.Fatal(code, log.String())
	}
	pdf := validatePDF(t, out)
	streams := make([]string, pdf.PageCount)
	refs := map[int]int{}
	var links []int
	for i := range streams {
		page, ref, _, err := pdf.PageDict(t.Context(), i+1, true)
		if err != nil {
			t.Fatal(err)
		}
		refs[ref.ObjectNumber.Value()] = i + 1
		data, err := pdf.PageContent(page, i+1)
		if err != nil {
			t.Fatal(err)
		}
		streams[i] = string(data)
		obj, ok := page.Find("Annots")
		if !ok {
			continue
		}
		arr, err := pdf.DereferenceArray(obj)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range arr {
			dict, err := pdf.DereferenceDict(it)
			if err != nil {
				t.Fatal(err)
			}
			dest, ok := dict.Find("Dest")
			if !ok {
				continue
			}
			target, err := pdf.DereferenceArray(dest)
			if err != nil || len(target) < 1 {
				t.Fatal("bad destination", err)
			}
			links = append(links, target[0].(types.IndirectRef).ObjectNumber.Value())
		}
	}
	for i, id := range links {
		links[i] = refs[id]
	}
	return streams, links
}
func TestEndToEnd_Repagination(t *testing.T) {
	for _, section := range []bool{false, true} {
		a, b := testpdf.OverflowPair(false, section)
		for range 2 {
			streams, links := runComparison(t, a, b)
			plain, _ := runComparison(t, a, b, "--no-summary")
			if len(streams) != 3 || !slices.Equal(streams[1:], plain) {
				t.Fatal("unexpected spread count or changed content")
			}
			if section {
				if !slices.Equal(links, []int{3}) {
					t.Error(links)
				}
			} else if len(links) != 0 || !strings.Contains(streams[0], "0 changes found") {
				t.Error("unexpected changes", links)
			}
			a, b = b, a
		}
	}
}
func TestEndToEnd_RepaginationCascade(t *testing.T) {
	a, b := testpdf.PaginationCascade(false), testpdf.PaginationCascade(true)
	for range 2 {
		streams, links := runComparison(t, a, b)
		again, _ := runComparison(t, a, b)
		if !slices.Equal(streams, again) {
			t.Fatal("non-deterministic output")
		}
		if len(streams) != 22 {
			t.Fatal("pages", len(streams))
		}
		want := []int{3, 6}
		for i := 7; i <= 21; i++ {
			want = append(want, i+1)
		}
		if !slices.Equal(links, want) {
			t.Errorf("destinations %v want %v", links, want)
		}
		for i, page := range streams[1:] {
			n := i + 1
			if strings.Contains(page, "PAGE ADDED") || strings.Contains(page, "PAGE DELETED") {
				t.Errorf("false orphan %d", n)
			}
			if n == 6 && strings.Count(page, "Page Do") != 1 || n != 6 && strings.Count(page, "Page Do") != 2 {
				t.Errorf("wrong page placement %d", n)
			}
			edits := 0
			for _, ln := range strings.Split(page, "\n") {
				if !strings.HasPrefix(ln, "q /GSAddFill") && !strings.HasPrefix(ln, "q /GSDelFill") {
					continue
				}
				edits++
				var y float64
				if _, err := fmt.Sscan(strings.Fields(ln)[8], &y); err != nil {
					t.Fatal(err)
				}
				if n >= 7 && y < 40 {
					continue
				}
				if n == 2 && y > 540 && y < 600 || n == 5 && y > 190 && y < 230 || n == 11 && y > 450 && y < 470 || n == 16 && y > 370 && y < 390 {
					continue
				}
				t.Errorf("unexpected mark %d: %s", n, ln)
				break
			}
			if slices.Contains(want, n+1) && edits == 0 {
				t.Errorf("missing edit %d", n)
			}
			if (n == 11 || n == 16) && edits != 4 {
				t.Errorf("spread %d: got %d marks want two changed words and two folios", n, edits)
			}
		}
		a, b = b, a
	}
}
