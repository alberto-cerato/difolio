package diff

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkRepagination(b *testing.B) {
	for _, n := range []int{512, 2048, 8192} {
		repeat := strings.Repeat("same four word passage ", n/4)
		for _, tc := range []struct {
			name     string
			old, new []string
		}{
			{"repeated", []string{"old " + repeat + "end"}, []string{"new " + repeat + "last"}},
			{"rewritten", []string{numbered(0, n)}, []string{numbered(n, n)}},
			{"segmented", []string{numbered(0, n)}, []string{numbered(0, n/2), numbered(n/2, n/2)}},
			{"displaced", []string{"start " + repeat + "end"}, []string{"start " + numbered(0, n), repeat + "last"}},
		} {
			b.Run(fmt.Sprintf("%s/%d", tc.name, n), func(b *testing.B) {
				x, y := partition(tc.old), partition(tc.new)
				b.ReportAllocs()
				for b.Loop() {
					if _, err := Compare(x, y, Options{Now: fixedTime}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
