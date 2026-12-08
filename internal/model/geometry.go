// Package model defines core geometry primitives and extracted PDF document structures.
package model

import "math"

// Point represents a 2D point in canonical top-down page coordinates (points, 1/72 in).
type Point struct {
	X float64
	Y float64
}

// Rect represents an axis-aligned bounding box in canonical top-down page coordinates.
// X is the left edge, Y is the top edge, and Width/Height are non-negative extents.
type Rect struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// NewRect constructs a Rect from left, top, right, and bottom coordinates, normalizing
// inverted bounds so Width and Height are never negative.
func NewRect(left, top, right, bottom float64) Rect {
	if right < left {
		left, right = right, left
	}
	if bottom < top {
		top, bottom = bottom, top
	}
	return Rect{
		X:      left,
		Y:      top,
		Width:  right - left,
		Height: bottom - top,
	}
}

// IsEmpty reports whether the rectangle has zero or negative area.
func (r Rect) IsEmpty() bool {
	return r.Width <= 0 || r.Height <= 0
}

// Right returns the right X coordinate of the rectangle.
func (r Rect) Right() float64 {
	return r.X + r.Width
}

// Bottom returns the bottom Y coordinate of the rectangle.
func (r Rect) Bottom() float64 {
	return r.Y + r.Height
}

// Area returns the non-negative area of the rectangle, returning 0 for empty rectangles.
func (r Rect) Area() float64 {
	if r.IsEmpty() {
		return 0
	}
	return r.Width * r.Height
}

// Center returns the midpoint of the rectangle.
func (r Rect) Center() Point {
	return Point{
		X: r.X + r.Width/2,
		Y: r.Y + r.Height/2,
	}
}

// Union returns the smallest axis-aligned rectangle enclosing both r and other.
// Empty rectangles are ignored so they do not pull the union toward the origin.
func (r Rect) Union(other Rect) Rect {
	if r.IsEmpty() {
		return other
	}
	if other.IsEmpty() {
		return r
	}
	left := math.Min(r.X, other.X)
	top := math.Min(r.Y, other.Y)
	right := math.Max(r.Right(), other.Right())
	bottom := math.Max(r.Bottom(), other.Bottom())
	return Rect{
		X:      left,
		Y:      top,
		Width:  right - left,
		Height: bottom - top,
	}
}

// Expand returns a rectangle expanded outward by margin on all four sides.
func (r Rect) Expand(margin float64) Rect {
	if r.IsEmpty() {
		return r
	}
	w := r.Width + 2*margin
	h := r.Height + 2*margin
	if w <= 0 || h <= 0 {
		return Rect{}
	}
	return Rect{
		X:      r.X - margin,
		Y:      r.Y - margin,
		Width:  w,
		Height: h,
	}
}

// Intersects reports whether r and other have a non-empty overlapping region.
func (r Rect) Intersects(other Rect) bool {
	if r.IsEmpty() || other.IsEmpty() {
		return false
	}
	return r.X < other.Right() && r.Right() > other.X &&
		r.Y < other.Bottom() && r.Bottom() > other.Y
}

// Intersection returns the overlapping rectangle between r and other, or an empty Rect.
func (r Rect) Intersection(other Rect) Rect {
	if !r.Intersects(other) {
		return Rect{}
	}
	left := math.Max(r.X, other.X)
	top := math.Max(r.Y, other.Y)
	right := math.Min(r.Right(), other.Right())
	bottom := math.Min(r.Bottom(), other.Bottom())
	return Rect{
		X:      left,
		Y:      top,
		Width:  right - left,
		Height: bottom - top,
	}
}

// IoU returns the Intersection-over-Union ratio in [0, 1].
// It guards against empty rectangles and division by zero by returning 0.
func (r Rect) IoU(other Rect) float64 {
	if r.IsEmpty() || other.IsEmpty() {
		return 0
	}
	inter := r.Intersection(other).Area()
	if inter <= 0 {
		return 0
	}
	union := r.Area() + other.Area() - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}

// Clip constrains r to lie within bounds [0, pageWidth] x [0, pageHeight].
func (r Rect) Clip(pageWidth, pageHeight float64) Rect {
	if r.IsEmpty() || pageWidth <= 0 || pageHeight <= 0 {
		return Rect{}
	}
	return r.Intersection(Rect{X: 0, Y: 0, Width: pageWidth, Height: pageHeight})
}

// DistanceTo returns the Euclidean distance between the centers of r and other.
func (r Rect) DistanceTo(other Rect) float64 {
	c1 := r.Center()
	c2 := other.Center()
	return math.Hypot(c1.X-c2.X, c1.Y-c2.Y)
}

// YRange represents a vertical interval [MinY, MaxY] in canonical top-down coordinates.
type YRange struct {
	MinY float64
	MaxY float64
}

// IsEmpty reports whether the vertical range has zero or negative span.
func (y YRange) IsEmpty() bool {
	return y.MaxY <= y.MinY
}

// Mid returns the midpoint of the vertical range.
func (y YRange) Mid() float64 {
	return (y.MinY + y.MaxY) / 2
}

// PageTransform maps coordinates from a single source page's canonical top-down space
// into a spread's canvas space (and PDF bottom-up rendering coordinates).
type PageTransform struct {
	Scale      float64
	OffsetX    float64
	OffsetY    float64
	PageHeight float64
}

// FitSlot computes an aspect-ratio-preserving PageTransform placing a source page of
// size (pageW, pageH) centered inside a slot at (slotX, slotY) of size (slotW, slotH).
// Zero or negative dimensions safely yield an identity scale of 1.
func FitSlot(pageW, pageH, slotX, slotY, slotW, slotH float64) PageTransform {
	if pageW <= 0 || pageH <= 0 || slotW <= 0 || slotH <= 0 {
		return PageTransform{
			Scale:      1,
			OffsetX:    slotX,
			OffsetY:    slotY,
			PageHeight: math.Max(pageH, 0),
		}
	}
	scale := math.Min(slotW/pageW, slotH/pageH)
	if scale <= 0 {
		scale = 1
	}
	scaledW := pageW * scale
	scaledH := pageH * scale
	return PageTransform{
		Scale:      scale,
		OffsetX:    slotX + (slotW-scaledW)/2,
		OffsetY:    slotY + (slotH-scaledH)/2,
		PageHeight: pageH,
	}
}

// MapPoint transforms a canonical top-down page point into top-down spread coordinates.
func (t PageTransform) MapPoint(p Point) Point {
	s := t.Scale
	if s <= 0 {
		s = 1
	}
	return Point{
		X: t.OffsetX + p.X*s,
		Y: t.OffsetY + p.Y*s,
	}
}

// MapRect transforms a canonical top-down page rectangle into top-down spread coordinates.
func (t PageTransform) MapRect(r Rect) Rect {
	if r.IsEmpty() {
		return Rect{}
	}
	s := t.Scale
	if s <= 0 {
		s = 1
	}
	return Rect{
		X:      t.OffsetX + r.X*s,
		Y:      t.OffsetY + r.Y*s,
		Width:  r.Width * s,
		Height: r.Height * s,
	}
}

// MapY transforms a canonical top-down page Y coordinate into top-down spread Y.
func (t PageTransform) MapY(y float64) float64 {
	s := t.Scale
	if s <= 0 {
		s = 1
	}
	return t.OffsetY + y*s
}

// ToPDFY converts a top-down spread Y coordinate into PDF bottom-up user space for a canvas of height canvasH.
func ToPDFY(topDownY, canvasH float64) float64 {
	return canvasH - topDownY
}

// ToPDFRect converts a top-down spread rectangle into PDF bottom-up (x, y, width, height).
func ToPDFRect(r Rect, canvasH float64) (x, y, w, h float64) {
	return r.X, canvasH - r.Bottom(), r.Width, r.Height
}
