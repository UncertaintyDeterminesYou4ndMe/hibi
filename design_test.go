package main

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// relativeLuminance follows WCAG 2.x for an opaque sRGB color.
func relativeLuminance(c s.Color) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func contrastRatio(a, b s.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestPaletteMeetsWCAGContrast checks WCAG 2.2 AA: text at 4.5:1 (1.4.3)
// and graphics that carry meaning at 3:1 (1.4.11), against every background
// a task row can have: the paper or the system's material, bare or under
// the hover or selection wash. The material's color depends on what is
// behind the panel; the bound of each mode is a deliberately dark (light
// mode) or light (dark mode) one for it.
func TestPaletteMeetsWCAGContrast(t *testing.T) {
	modes := []struct {
		name        string
		p           palette
		materialEnd s.Color
	}{
		{"light", lightPalette, s.Hex("#E5E5E5")},
		{"dark", darkPalette, s.Hex("#3A3A3A")},
	}
	for _, m := range modes {
		p := m.p
		backgrounds := map[string]s.Color{}
		for base, color := range map[string]s.Color{"paper": p.Paper, "material bound": m.materialEnd} {
			backgrounds[base] = color
			backgrounds["hovered row on "+base] = p.Hover.Over(color)
			backgrounds["selected row on "+base] = p.Selected.Over(color)
		}
		text := map[string]s.Color{"Ink": p.Ink, "Muted": p.Muted}
		graphics := map[string]s.Color{"Faint (circle, plus)": p.Faint}
		for q := 1; q <= 4; q++ {
			graphics["quadrant "+string(rune('0'+q))] = p.quadrantColor(q)
		}
		for bgName, bg := range backgrounds {
			for name, c := range text {
				if r := contrastRatio(c, bg); r < 4.5 {
					t.Errorf("%s: text %s on %s is %.2f:1, want 4.5:1", m.name, name, bgName, r)
				}
			}
			for name, c := range graphics {
				if r := contrastRatio(c, bg); r < 3 {
					t.Errorf("%s: graphic %s on %s is %.2f:1, want 3:1", m.name, name, bgName, r)
				}
			}
		}
		// The paper's color on Ink: the primary button's label, and the
		// check on a done task's Faint circle.
		if r := contrastRatio(p.Paper, p.Ink); r < 4.5 {
			t.Errorf("%s: paper on Ink is %.2f:1, want 4.5:1", m.name, r)
		}
		if r := contrastRatio(p.Paper, p.Faint); r < 3 {
			t.Errorf("%s: paper on Faint is %.2f:1, want 3:1", m.name, r)
		}
		// A switch's white knob on the track of one that is on.
		if r := contrastRatio(s.Hex("#FFFFFF"), p.On); r < 3 {
			t.Errorf("%s: the knob on a switch that is on is %.2f:1, want 3:1", m.name, r)
		}
	}
}

// Selected text keeps the system's highlight: a gray of the palette would
// vanish into the fill of the row being edited.
func TestSelectionKeepsTheSystemHighlight(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p, theme := lightPalette, func(show func()) s.Color {
			var c *ui.Context
			tt := ui.NewTesterWith(func() { c = ui.Current(); show() }, 100, 100, ui.TesterOptions{Dark: dark})
			defer tt.Close()
			return c.Theme().Selection
		}
		if dark {
			p = darkPalette
		}
		system, selection := theme(func() {}), theme(applyTheme)
		if selection != system {
			t.Errorf("dark=%v: selection %v, the system's %v", dark, selection, system)
		}
		for _, fill := range []s.Color{p.Paper, p.Surface, p.Soft, p.Hover.Over(p.Paper), p.Selected.Over(p.Paper)} {
			if selection == fill {
				t.Errorf("dark=%v: selection is a row fill %v", dark, fill)
			}
		}
	}
}
