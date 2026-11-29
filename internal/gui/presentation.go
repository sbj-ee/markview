package gui

import (
	"regexp"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/sbj-ee/markview/internal/markdown"
)

const (
	presentationDefaultZoom = 1.8
	presentationMinZoom     = 1.0
	presentationMaxZoom     = 3.5
	presentationZoomStep    = 0.2
	// presentationMaxWidth is the widest a slide's text column gets, in
	// unscaled units; it grows with zoom so line lengths stay readable.
	presentationMaxWidth = 620
)

// PresentationView displays markdown as full-screen slides in its own window.
type PresentationView struct {
	app      fyne.App
	parent   fyne.Window
	win      fyne.Window
	parser   *markdown.Parser
	basePath string

	slides  []string
	current int
	zoom    float32

	slideHolder *fyne.Container
	counter     *canvas.Text
	hint        *canvas.Text
	progress    *progressBar
}

var (
	slideSeparator  = regexp.MustCompile(`^ {0,3}(-{3,}|\*{3,}|_{3,})\s*$`)
	fenceOpen       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	frontMatterLine = regexp.MustCompile(`^[A-Za-z0-9_-]+\s*:`)
)

// stripFrontMatter removes a leading YAML front matter block, if present.
func stripFrontMatter(md string) string {
	lines := strings.Split(md, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return md
	}
	for i := 1; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if l == "---" || l == "..." {
			// Only treat it as front matter if it looks like YAML keys.
			for _, fl := range lines[1:i] {
				if strings.TrimSpace(fl) == "" {
					continue
				}
				if frontMatterLine.MatchString(fl) {
					return strings.Join(lines[i+1:], "\n")
				}
				return md
			}
			return md
		}
	}
	return md
}

// splitIntoSlides splits markdown into slides on thematic breaks
// (---, ***, ___ on their own line), ignoring breaks inside code fences
// and any leading front matter.
func splitIntoSlides(md string) []string {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	md = stripFrontMatter(md)

	var slides []string
	var cur []string
	fence := ""

	flush := func() {
		s := strings.TrimSpace(strings.Join(cur, "\n"))
		if s != "" {
			slides = append(slides, s)
		}
		cur = cur[:0]
	}

	for _, line := range strings.Split(md, "\n") {
		if fence != "" {
			if strings.HasPrefix(strings.TrimSpace(line), fence) {
				fence = ""
			}
			cur = append(cur, line)
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil {
			fence = m[1]
			cur = append(cur, line)
			continue
		}
		if slideSeparator.MatchString(line) {
			flush()
			continue
		}
		cur = append(cur, line)
	}
	flush()
	return slides
}

// presentationTheme scales text and spacing of the base theme for slides.
type presentationTheme struct {
	fyne.Theme
	scale float32
}

func (t *presentationTheme) Size(name fyne.ThemeSizeName) float32 {
	s := t.Theme.Size(name)
	switch name {
	case theme.SizeNameText, theme.SizeNameHeadingText, theme.SizeNameSubHeadingText,
		theme.SizeNameCaptionText, theme.SizeNameInlineIcon,
		"heading1", "heading2", "heading3", "heading4", "heading5", "heading6":
		return s * t.scale
	case theme.SizeNamePadding, theme.SizeNameInnerPadding:
		// The app theme uses very tight padding; slides need room to breathe.
		if s < 4 {
			s = 4
		}
		return s * t.scale
	case theme.SizeNameLineSpacing:
		if s < 2 {
			s = 2
		}
		return s * t.scale
	}
	return s
}

// slideLayout centres its single child horizontally with a capped width.
type slideLayout struct {
	maxWidth func() float32
}

func (l *slideLayout) width(avail float32) float32 {
	w := avail * 0.88
	if mw := l.maxWidth(); w > mw {
		w = mw
	}
	return w
}

func (l *slideLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		w := l.width(size.Width)
		o.Resize(fyne.NewSize(w, size.Height))
		o.Move(fyne.NewPos((size.Width-w)/2, 0))
	}
}

func (l *slideLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	var min fyne.Size
	for _, o := range objs {
		min = min.Max(o.MinSize())
	}
	return min
}

// progressBar is a thin bar showing how far through the deck we are.
type progressBar struct {
	widget.BaseWidget
	track, fill *canvas.Rectangle
	fraction    float32
}

func newProgressBar() *progressBar {
	p := &progressBar{
		track: canvas.NewRectangle(theme.Color(theme.ColorNameSeparator)),
		fill:  canvas.NewRectangle(theme.Color(theme.ColorNamePrimary)),
	}
	p.ExtendBaseWidget(p)
	return p
}

func (p *progressBar) SetFraction(f float32) {
	p.fraction = f
	p.Refresh()
}

func (p *progressBar) CreateRenderer() fyne.WidgetRenderer {
	return &progressRenderer{bar: p}
}

type progressRenderer struct{ bar *progressBar }

func (r *progressRenderer) Layout(size fyne.Size) {
	r.bar.track.Resize(size)
	r.bar.fill.Resize(fyne.NewSize(size.Width*r.bar.fraction, size.Height))
}
func (r *progressRenderer) MinSize() fyne.Size { return fyne.NewSize(10, 4) }
func (r *progressRenderer) Refresh() {
	r.bar.track.FillColor = theme.Color(theme.ColorNameSeparator)
	r.bar.fill.FillColor = theme.Color(theme.ColorNamePrimary)
	r.Layout(r.bar.Size())
	canvas.Refresh(r.bar)
}
func (r *progressRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bar.track, r.bar.fill}
}
func (r *progressRenderer) Destroy() {}

// NewPresentationView creates a presentation of the given markdown.
// basePath is used to resolve relative image paths.
func NewPresentationView(app fyne.App, parent fyne.Window, parser *markdown.Parser, md, basePath string) *PresentationView {
	p := &PresentationView{
		app:      app,
		parent:   parent,
		parser:   parser,
		basePath: basePath,
		zoom:     presentationDefaultZoom,
	}
	p.slides = splitIntoSlides(md)
	if len(p.slides) == 0 {
		p.slides = []string{"# Nothing to present\n\nThis document is empty."}
	}
	return p
}

// Show opens the presentation full screen.
func (p *PresentationView) Show() {
	p.win = p.app.NewWindow("Presentation")
	p.win.SetPadded(false)

	p.slideHolder = container.NewStack()

	p.counter = canvas.NewText("", theme.Color(theme.ColorNamePlaceHolder))
	p.counter.TextSize = theme.CaptionTextSize() * 1.2
	p.hint = canvas.NewText("←/→ or Space to navigate  ·  +/− zoom  ·  F fullscreen  ·  Esc exit",
		theme.Color(theme.ColorNamePlaceHolder))
	p.hint.TextSize = theme.CaptionTextSize() * 1.2

	prevBtn := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), p.prev)
	prevBtn.Importance = widget.LowImportance
	nextBtn := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), p.next)
	nextBtn.Importance = widget.LowImportance
	closeBtn := widget.NewButtonWithIcon("", theme.CancelIcon(), p.close)
	closeBtn.Importance = widget.LowImportance

	p.progress = newProgressBar()

	footer := container.NewVBox(
		p.progress,
		container.NewPadded(container.NewHBox(
			prevBtn, p.counter, nextBtn,
			layout.NewSpacer(),
			p.hint,
			layout.NewSpacer(),
			closeBtn,
		)),
	)

	bg := canvas.NewRectangle(theme.Color(theme.ColorNameBackground))
	p.win.SetContent(container.NewStack(bg, container.NewBorder(nil, footer, nil, nil, p.slideHolder)))

	p.win.Canvas().SetOnTypedKey(p.handleKey)
	p.win.Canvas().SetOnTypedRune(p.handleRune)
	p.win.SetOnClosed(func() {
		if p.parent != nil {
			p.parent.RequestFocus()
		}
	})

	p.render()
	p.win.Resize(fyne.NewSize(1280, 800))
	p.win.SetFullScreen(true)
	p.win.Show()
}

func (p *PresentationView) handleKey(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyRight, fyne.KeyDown, fyne.KeySpace, fyne.KeyPageDown, fyne.KeyReturn, fyne.KeyEnter:
		p.next()
	case fyne.KeyLeft, fyne.KeyUp, fyne.KeyPageUp, fyne.KeyBackspace:
		p.prev()
	case fyne.KeyHome:
		p.goTo(0)
	case fyne.KeyEnd:
		p.goTo(len(p.slides) - 1)
	case fyne.KeyEscape:
		p.close()
	}
}

func (p *PresentationView) handleRune(r rune) {
	switch r {
	case '+', '=':
		p.setZoom(p.zoom + presentationZoomStep)
	case '-', '_':
		p.setZoom(p.zoom - presentationZoomStep)
	case '0':
		p.setZoom(presentationDefaultZoom)
	case 'f', 'F':
		p.win.SetFullScreen(!p.win.FullScreen())
	case 'n', 'j':
		p.next()
	case 'p', 'k':
		p.prev()
	case 'q':
		p.close()
	}
}

func (p *PresentationView) close() {
	if p.win != nil {
		p.win.Close()
	}
}

func (p *PresentationView) next() { p.goTo(p.current + 1) }
func (p *PresentationView) prev() { p.goTo(p.current - 1) }

func (p *PresentationView) goTo(i int) {
	if i < 0 || i >= len(p.slides) || i == p.current {
		return
	}
	p.current = i
	p.render()
}

func (p *PresentationView) setZoom(z float32) {
	if z < presentationMinZoom {
		z = presentationMinZoom
	}
	if z > presentationMaxZoom {
		z = presentationMaxZoom
	}
	if z == p.zoom {
		return
	}
	p.zoom = z
	p.render()
}

// render draws the current slide.
func (p *PresentationView) render() {
	var body fyne.CanvasObject
	obj, err := p.parser.ParseWithBasePath([]byte(p.slides[p.current]), p.basePath)
	if err != nil || obj == nil {
		body = widget.NewLabel(p.slides[p.current])
	} else {
		body = obj
	}

	zoom := p.zoom
	column := container.New(&slideLayout{maxWidth: func() float32 {
		return presentationMaxWidth * zoom
	}}, body)

	// Spacers centre short slides vertically; long slides scroll.
	scroll := container.NewVScroll(container.NewVBox(
		layout.NewSpacer(),
		column,
		layout.NewSpacer(),
	))

	scaled := container.NewThemeOverride(scroll, &presentationTheme{
		Theme: p.app.Settings().Theme(),
		scale: zoom,
	})

	p.slideHolder.Objects = []fyne.CanvasObject{container.NewPadded(scaled)}
	p.slideHolder.Refresh()
	// Re-apply the override now that the slide's widgets have renderers;
	// otherwise widgets built while the window is visible keep the base sizes.
	scaled.Refresh()

	total := len(p.slides)
	p.counter.Text = strconv.Itoa(p.current+1) + " / " + strconv.Itoa(total)
	p.counter.Refresh()
	if total > 1 {
		p.progress.SetFraction(float32(p.current+1) / float32(total))
	} else {
		p.progress.SetFraction(1)
	}
}

// ShowPresentationMode shows the markdown as a full-screen presentation.
func ShowPresentationMode(app fyne.App, parent fyne.Window, parser *markdown.Parser, md, basePath string) {
	NewPresentationView(app, parent, parser, md, basePath).Show()
}
