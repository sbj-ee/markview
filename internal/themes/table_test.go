package themes

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// Header text must stay readable (WCAG AA, 4.5:1) on the tinted header in
// every theme, and the header must stand out from the page.
func TestTableHeaderContrastAllThemes(t *testing.T) {
	v := theme.VariantDark
	for tt := ThemeLight; tt <= ThemeChiliPepper; tt++ {
		th := NewMarkViewTheme(tt)
		page := th.Color(theme.ColorNameBackground, v)
		header := th.Color(ColorNameTableHeaderBackground, v)
		text := th.Color(ColorNameTableHeader, v)

		if c := ContrastRatio(text, header); c < 4.5 {
			t.Errorf("%s: header text contrast %.2f < 4.5", tt.Name(), c)
		}
		if c := ContrastRatio(header, page); c < 1.15 {
			t.Errorf("%s: header barely differs from page (%.2f)", tt.Name(), c)
		}
		t.Logf("%-16s text %.1f:1  header vs page %.2f:1", tt.Name(), ContrastRatio(text, header), ContrastRatio(header, page))
	}
}

// Every theme must define visible heading colours (the renderer uses these
// custom names; an undefined one falls back to transparent).
func TestHeadingColorsDefinedAllThemes(t *testing.T) {
	v := theme.VariantDark
	for tt := ThemeLight; tt <= ThemeChiliPepper; tt++ {
		th := NewMarkViewTheme(tt)
		page := th.Color(theme.ColorNameBackground, v)
		for _, name := range []string{"heading1", "heading3"} {
			c := th.Color(fyne.ThemeColorName(name), v)
			if _, _, _, a := c.RGBA(); a == 0 {
				t.Errorf("%s: %s is transparent", tt.Name(), name)
			} else if r := ContrastRatio(c, page); r < 2.5 { // Solarized yellow is ~3:1 by design
				t.Errorf("%s: %s contrast %.2f < 2.5", tt.Name(), name, r)
			}
		}
	}
}
