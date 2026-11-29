package themes

import (
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// Table header colours, derived from each theme's own palette so every
// theme gets a header that matches it and stays readable.
const (
	// ColorNameTableHeaderBackground is a soft tint of the primary colour.
	ColorNameTableHeaderBackground fyne.ThemeColorName = "tableHeaderBackground"
	// ColorNameTableHeader is the header text colour: the theme foreground,
	// nudged toward black or white if needed to reach WCAG AA contrast.
	ColorNameTableHeader fyne.ThemeColorName = "tableHeader"
)

const (
	tableHeaderTint        = 0.22
	tableHeaderMinContrast = 4.5
)

// tableHeaderColor resolves the derived table header colours.
func (m *MarkViewTheme) tableHeaderColor(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	bg := BlendColors(m.Color(theme.ColorNameBackground, v), m.Color(theme.ColorNamePrimary, v), tableHeaderTint)
	if name == ColorNameTableHeaderBackground {
		return bg
	}
	return EnsureContrast(m.Color(theme.ColorNameForeground, v), bg, tableHeaderMinContrast)
}

// BlendColors mixes a with b by fraction t (0 = a, 1 = b); the result is opaque.
func BlendColors(a, b color.Color, t float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	mix := func(x, y uint32) uint8 {
		return uint8(float64(x>>8)*(1-t) + float64(y>>8)*t + 0.5)
	}
	return color.NRGBA{R: mix(ar, br), G: mix(ag, bg), B: mix(ab, bb), A: 255}
}

// RelativeLuminance is the WCAG relative luminance of c.
func RelativeLuminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		s := float64(v>>8) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// ContrastRatio is the WCAG contrast ratio between two colours (1 to 21).
func ContrastRatio(a, b color.Color) float64 {
	la, lb := RelativeLuminance(a), RelativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// EnsureContrast returns fg, moved toward black or white (whichever the
// background contrasts with more) just far enough to reach min contrast.
func EnsureContrast(fg, bg color.Color, min float64) color.Color {
	if ContrastRatio(fg, bg) >= min {
		return fg
	}
	var target color.Color = color.White
	if ContrastRatio(color.Black, bg) > ContrastRatio(color.White, bg) {
		target = color.Black
	}
	for t := 0.05; t < 1; t += 0.05 {
		c := BlendColors(fg, target, t)
		if ContrastRatio(c, bg) >= min {
			return c
		}
	}
	return target
}
