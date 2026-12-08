package model

import (
	"math"
	"testing"
)

func almostEqual(a, b, eps float64) bool {
	return math.Abs(a-b) <= eps
}

func TestRect_GuardsAndOperations(t *testing.T) {
	tests := []struct {
		name      string
		a         Rect
		b         Rect
		wantEmpty bool
		wantArea  float64
		wantIoU   float64
		wantUnion Rect
	}{
		{
			name:      "zero rectangle is empty",
			a:         Rect{},
			b:         Rect{X: 10, Y: 20, Width: 30, Height: 40},
			wantEmpty: true,
			wantArea:  0,
			wantIoU:   0,
			wantUnion: Rect{X: 10, Y: 20, Width: 30, Height: 40},
		},
		{
			name:      "zero height does not divide by zero in IoU",
			a:         Rect{X: 0, Y: 0, Width: 100, Height: 0},
			b:         Rect{X: 0, Y: 0, Width: 100, Height: 0},
			wantEmpty: true,
			wantArea:  0,
			wantIoU:   0,
			wantUnion: Rect{X: 0, Y: 0, Width: 100, Height: 0},
		},
		{
			name:      "identical rectangles have IoU 1",
			a:         Rect{X: 10, Y: 10, Width: 20, Height: 30},
			b:         Rect{X: 10, Y: 10, Width: 20, Height: 30},
			wantEmpty: false,
			wantArea:  600,
			wantIoU:   1.0,
			wantUnion: Rect{X: 10, Y: 10, Width: 20, Height: 30},
		},
		{
			name:      "half overlap computes accurate IoU",
			a:         Rect{X: 0, Y: 0, Width: 20, Height: 10},
			b:         Rect{X: 10, Y: 0, Width: 20, Height: 10},
			wantEmpty: false,
			wantArea:  200,
			wantIoU:   100.0 / 300.0,
			wantUnion: Rect{X: 0, Y: 0, Width: 30, Height: 10},
		},
		{
			name:      "disjoint rectangles have IoU 0",
			a:         Rect{X: 0, Y: 0, Width: 10, Height: 10},
			b:         Rect{X: 20, Y: 20, Width: 10, Height: 10},
			wantEmpty: false,
			wantArea:  100,
			wantIoU:   0,
			wantUnion: Rect{X: 0, Y: 0, Width: 30, Height: 30},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a.IsEmpty(); got != tc.wantEmpty {
				t.Fatalf("IsEmpty() = %v, want %v", got, tc.wantEmpty)
			}
			if got := tc.a.Area(); !almostEqual(got, tc.wantArea, 1e-6) {
				t.Fatalf("Area() = %v, want %v", got, tc.wantArea)
			}
			if got := tc.a.IoU(tc.b); !almostEqual(got, tc.wantIoU, 1e-6) {
				t.Fatalf("IoU() = %v, want %v", got, tc.wantIoU)
			}
			if got := tc.a.Union(tc.b); got != tc.wantUnion {
				t.Fatalf("Union() = %+v, want %+v", got, tc.wantUnion)
			}
		})
	}
}

func TestFitSlot_ZeroAndMixedAspect(t *testing.T) {
	tests := []struct {
		name      string
		pageW     float64
		pageH     float64
		slotX     float64
		slotY     float64
		slotW     float64
		slotH     float64
		wantScale float64
		wantOffX  float64
		wantOffY  float64
	}{
		{
			name:      "zero page dimensions safely default to scale 1",
			pageW:     0,
			pageH:     0,
			slotX:     10,
			slotY:     20,
			slotW:     600,
			slotH:     800,
			wantScale: 1,
			wantOffX:  10,
			wantOffY:  20,
		},
		{
			name:      "landscape page fits centered inside taller portrait height slot",
			pageW:     792,
			pageH:     612,
			slotX:     642,
			slotY:     0,
			slotW:     792,
			slotH:     792,
			wantScale: 1,
			wantOffX:  642,
			wantOffY:  90,
		},
		{
			name:      "oversized page scales down preserving aspect ratio",
			pageW:     1000,
			pageH:     500,
			slotX:     0,
			slotY:     0,
			slotW:     500,
			slotH:     500,
			wantScale: 0.5,
			wantOffX:  0,
			wantOffY:  125,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tr := FitSlot(tc.pageW, tc.pageH, tc.slotX, tc.slotY, tc.slotW, tc.slotH)
			if !almostEqual(tr.Scale, tc.wantScale, 1e-6) {
				t.Fatalf("Scale = %v, want %v", tr.Scale, tc.wantScale)
			}
			if !almostEqual(tr.OffsetX, tc.wantOffX, 1e-6) || !almostEqual(tr.OffsetY, tc.wantOffY, 1e-6) {
				t.Fatalf("Offset = (%v, %v), want (%v, %v)", tr.OffsetX, tr.OffsetY, tc.wantOffX, tc.wantOffY)
			}
		})
	}
}

func TestPageTransform_ToPDFRect(t *testing.T) {
	tr := FitSlot(600, 800, 630, 0, 600, 800)
	mapped := tr.MapRect(Rect{X: 50, Y: 100, Width: 200, Height: 20})
	x, y, w, h := ToPDFRect(mapped, 800)
	if !almostEqual(x, 680, 1e-6) || !almostEqual(y, 680, 1e-6) || !almostEqual(w, 200, 1e-6) || !almostEqual(h, 20, 1e-6) {
		t.Fatalf("ToPDFRect = (%v, %v, %v, %v), want (680, 680, 200, 20)", x, y, w, h)
	}
}
