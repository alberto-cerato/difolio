// Package palette defines semantic color palettes and non-color redundancy cues for difolio.
package palette

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnknownPalette is returned when a requested palette name is not supported.
var ErrUnknownPalette = errors.New("unknown palette")

// Color represents an RGBA color with components normalized to [0, 1].
type Color struct {
	R     float64
	G     float64
	B     float64
	Alpha float64
}

// rgb creates a Color from 8-bit RGB channels and an alpha value in [0, 1].
func rgb(r, g, b uint8, alpha float64) Color {
	return Color{
		R:     float64(r) / 255.0,
		G:     float64(g) / 255.0,
		B:     float64(b) / 255.0,
		Alpha: alpha,
	}
}

// Palette encapsulates all semantic fill/stroke colors and non-color accessibility cues.
type Palette struct {
	Name string

	AdditionFill       Color
	AdditionStroke     Color
	DeletionFill       Color
	DeletionStroke     Color
	ModificationFill   Color
	ModificationStroke Color
	AssetStroke        Color
	ConnectorStroke    Color
	ShiftStroke        Color
	DividerStroke      Color

	// Redundant non-color visual cues (active for colorblind palette).
	AdditionUnderline      bool
	AdditionMarginGlyph    string
	DeletionMarginGlyph    string
	ModificationMarginDash float64
	AssetDashPattern       []float64
}

// Default returns the standard semantic Green / Red palette (--palette default),
// paired with non-color margin glyphs (+/-) and 2pt dotted asset outlines.
func Default() Palette {
	return Palette{
		Name:                   "default",
		AdditionFill:           rgb(0x2E, 0xA0, 0x43, 0.22),
		AdditionStroke:         rgb(0x1A, 0x7F, 0x37, 1.00),
		DeletionFill:           rgb(0xF8, 0x51, 0x49, 0.22),
		DeletionStroke:         rgb(0xCF, 0x22, 0x2E, 1.00),
		ModificationFill:       rgb(0xD2, 0x99, 0x22, 0.15),
		ModificationStroke:     rgb(0x9A, 0x67, 0x00, 1.00),
		AssetStroke:            rgb(0x82, 0x50, 0xDF, 1.00),
		ConnectorStroke:        rgb(0x6E, 0x77, 0x81, 0.35),
		ShiftStroke:            rgb(0x8C, 0x95, 0x9F, 0.30),
		DividerStroke:          rgb(0xD0, 0xD7, 0xDE, 1.00),
		AdditionUnderline:      false,
		AdditionMarginGlyph:    "+",
		DeletionMarginGlyph:    "-",
		ModificationMarginDash: 0,
		AssetDashPattern:       []float64{2, 2},
	}
}

// Colorblind returns the Okabe-Ito / Wong colorblind-safe palette with redundant non-color cues.
func Colorblind() Palette {
	return Palette{
		Name:                   "colorblind",
		AdditionFill:           rgb(0x00, 0x72, 0xB2, 0.22),
		AdditionStroke:         rgb(0x00, 0x4C, 0x7A, 1.00),
		DeletionFill:           rgb(0xD5, 0x5E, 0x00, 0.22),
		DeletionStroke:         rgb(0x9E, 0x42, 0x00, 1.00),
		ModificationFill:       rgb(0xF0, 0xE4, 0x42, 0.20),
		ModificationStroke:     rgb(0x85, 0x75, 0x00, 1.00),
		AssetStroke:            rgb(0xCC, 0x79, 0xA7, 1.00),
		ConnectorStroke:        rgb(0x57, 0x60, 0x6A, 0.40),
		ShiftStroke:            rgb(0x8C, 0x95, 0x9F, 0.30),
		DividerStroke:          rgb(0xD0, 0xD7, 0xDE, 1.00),
		AdditionUnderline:      true,
		AdditionMarginGlyph:    "+",
		DeletionMarginGlyph:    "-",
		ModificationMarginDash: 3.0,
		AssetDashPattern:       []float64{2, 2},
	}
}

// Lookup resolves a palette by CLI name ("default" or "colorblind").
func Lookup(name string) (Palette, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "default":
		return Default(), nil
	case "colorblind":
		return Colorblind(), nil
	default:
		return Palette{}, fmt.Errorf("%w %q (expected \"default\" or \"colorblind\")", ErrUnknownPalette, name)
	}
}
