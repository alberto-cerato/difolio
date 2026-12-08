package palette

import (
	"errors"
	"math"
	"testing"
)

func almostEq(a, b float64) bool {
	return math.Abs(a-b) < 1e-4
}

func TestLookup(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantName  string
		wantErr   bool
		wantGlyph string
	}{
		{name: "empty defaults to default", input: "", wantName: "default", wantGlyph: "+"},
		{name: "explicit default", input: "default", wantName: "default", wantGlyph: "+"},
		{name: "colorblind palette", input: "colorblind", wantName: "colorblind", wantGlyph: "+"},
		{name: "case insensitive colorblind", input: "ColorBlind", wantName: "colorblind", wantGlyph: "+"},
		{name: "invalid palette rejected", input: "neon", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Lookup(tc.input)
			if tc.wantErr {
				if !errors.Is(err, ErrUnknownPalette) {
					t.Fatalf("Lookup(%q) error = %v, want ErrUnknownPalette", tc.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Lookup(%q) unexpected error: %v", tc.input, err)
			}
			if p.Name != tc.wantName {
				t.Fatalf("Name = %q, want %q", p.Name, tc.wantName)
			}
			if p.AdditionMarginGlyph != tc.wantGlyph {
				t.Fatalf("AdditionMarginGlyph = %q, want %q", p.AdditionMarginGlyph, tc.wantGlyph)
			}
		})
	}
}

func TestPaletteValues(t *testing.T) {
	def := Default()
	if !almostEq(def.AdditionFill.Alpha, 0.22) || !almostEq(def.ModificationFill.Alpha, 0.15) || !almostEq(def.ConnectorStroke.Alpha, 0.35) {
		t.Fatalf("unexpected default palette alphas: %+v", def)
	}
	if def.AdditionUnderline || def.AdditionMarginGlyph != "+" || def.DeletionMarginGlyph != "-" {
		t.Fatalf("default palette should enable +/- glyphs without full addition underline: %+v", def)
	}
	if len(def.AssetDashPattern) != 2 || def.AssetDashPattern[0] != 2 || def.AssetDashPattern[1] != 2 {
		t.Fatalf("default AssetDashPattern = %v, want [2 2]", def.AssetDashPattern)
	}

	cb := Colorblind()
	if !almostEq(cb.AdditionFill.Alpha, 0.22) || !almostEq(cb.ModificationFill.Alpha, 0.20) || !almostEq(cb.ConnectorStroke.Alpha, 0.40) {
		t.Fatalf("unexpected colorblind palette alphas: %+v", cb)
	}
	if !cb.AdditionUnderline || cb.AdditionMarginGlyph != "+" || cb.DeletionMarginGlyph != "-" || !almostEq(cb.ModificationMarginDash, 3.0) {
		t.Fatalf("missing colorblind non-color cues: %+v", cb)
	}
	if len(cb.AssetDashPattern) != 2 || cb.AssetDashPattern[0] != 2 {
		t.Fatalf("AssetDashPattern = %v, want [2 2]", cb.AssetDashPattern)
	}
}
