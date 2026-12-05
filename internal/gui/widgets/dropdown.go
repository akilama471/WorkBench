package widgets

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// DropdownColors defines every color used by a Dropdown.
type DropdownColors struct {
	Background         color.NRGBA
	BackgroundHover    color.NRGBA
	BackgroundDisabled color.NRGBA
	Border             color.NRGBA
	BorderHover        color.NRGBA
	BorderFocus        color.NRGBA
	Text               color.NRGBA
	TextMuted          color.NRGBA
	TextDisabled       color.NRGBA
	Accent             color.NRGBA
	AccentSoft         color.NRGBA
	Menu               color.NRGBA
	MenuBorder         color.NRGBA
	ItemHover          color.NRGBA
}

// DropdownStyle configures the appearance of a Dropdown. A single style value
// is typically created once and shared by every dropdown in the application.
type DropdownStyle struct {
	Theme       *material.Theme
	Colors      DropdownColors
	ChevronDown *widget.Icon
	ChevronUp   *widget.Icon
	Check       *widget.Icon

	// Width of the trigger and menu. Zero means 180dp.
	Width unit.Dp
	// TextSize of labels. Zero means 13sp.
	TextSize unit.Sp
	// MaxMenuHeight caps the menu height. Zero means 400dp.
	MaxMenuHeight unit.Dp
}

// Dropdown is a select control whose option menu floats above the rest of the
// UI, so opening it never resizes the parent container. Pressing anywhere
// outside the menu closes it. The zero value is ready to use.
type Dropdown struct {
	open     bool
	openedAt time.Time
	toggle   widget.Clickable
	items    map[string]*widget.Clickable
	// scrim is the event tag for the invisible full-window layer beneath the
	// open menu.
	scrim int
}

const dropdownAnimation = 140 * time.Millisecond

// IsOpen reports whether the menu is currently shown.
func (d *Dropdown) IsOpen() bool { return d.open }

// Close hides the menu.
func (d *Dropdown) Close() { d.open = false }

// Update processes input and returns the option chosen this frame, if any.
// Call it once per frame before Layout.
func (d *Dropdown) Update(gtx layout.Context, options []string) (string, bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.scrim, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, isPointer := ev.(pointer.Event); isPointer && e.Kind == pointer.Press {
			d.open = false
		}
	}
	if d.toggle.Clicked(gtx) {
		d.open = !d.open
		d.openedAt = gtx.Now
	}
	if !d.open {
		return "", false
	}
	for _, opt := range options {
		if d.item(opt).Clicked(gtx) {
			d.open = false
			return opt, true
		}
	}
	return "", false
}

// Layout draws the trigger and, when open, schedules the floating menu.
// The returned dimensions cover the trigger only.
func (d *Dropdown) Layout(gtx layout.Context, s DropdownStyle, current, placeholder string, options []string, enabled bool) layout.Dimensions {
	canOpen := enabled && len(options) > 0
	if !canOpen {
		d.open = false
	}
	width := gtx.Dp(orDp(s.Width, 180))
	if width > gtx.Constraints.Max.X {
		width = gtx.Constraints.Max.X
	}

	dims := d.layoutTrigger(gtx, s, width, current, placeholder, canOpen)
	if !d.open {
		return dims
	}

	progress := d.progress(gtx)
	menuGtx := gtx
	menuGtx.Constraints = layout.Exact(image.Pt(width, 0))
	menuGtx.Constraints.Max.Y = gtx.Dp(orDp(s.MaxMenuHeight, 400))

	macro := op.Record(gtx.Ops)
	func() {
		// Outside-click catcher covering the whole window, beneath the menu.
		const far = 1 << 16
		area := clip.Rect{Min: image.Pt(-far, -far), Max: image.Pt(far, far)}.Push(gtx.Ops)
		event.Op(gtx.Ops, &d.scrim)
		area.Pop()
	}()
	func() {
		defer op.Offset(image.Pt(0, dims.Size.Y+gtx.Dp(6))).Push(gtx.Ops).Pop()
		inner := op.Record(gtx.Ops)
		menuDims := d.layoutMenu(menuGtx, s, current, options)
		menu := inner.Stop()

		// Reveal the menu progressively from the top.
		height := int(float32(menuDims.Size.Y) * progress)
		pad := gtx.Dp(10)
		defer clip.Rect{Min: image.Pt(-pad, -pad), Max: image.Pt(menuDims.Size.X+pad, height+pad)}.Push(gtx.Ops).Pop()
		menu.Add(gtx.Ops)
	}()
	op.Defer(gtx.Ops, macro.Stop())
	return dims
}

func (d *Dropdown) item(opt string) *widget.Clickable {
	if d.items == nil {
		d.items = make(map[string]*widget.Clickable)
	}
	c, ok := d.items[opt]
	if !ok {
		c = new(widget.Clickable)
		d.items[opt] = c
	}
	return c
}

// progress returns the eased open-animation progress in [0,1] and requests
// another frame only while the animation is running.
func (d *Dropdown) progress(gtx layout.Context) float32 {
	elapsed := gtx.Now.Sub(d.openedAt)
	if elapsed >= dropdownAnimation {
		return 1
	}
	gtx.Execute(op.InvalidateCmd{})
	t := max(float32(elapsed)/float32(dropdownAnimation), 0)
	inv := 1 - t
	return 1 - inv*inv*inv // ease-out cubic
}

func (d *Dropdown) layoutTrigger(gtx layout.Context, s DropdownStyle, width int, current, placeholder string, canOpen bool) layout.Dimensions {
	c := s.Colors
	height := gtx.Dp(36)
	gtx.Constraints = layout.Exact(image.Pt(width, height))
	if !canOpen {
		gtx = gtx.Disabled()
	}
	label := current
	if label == "" {
		label = placeholder
	}
	return d.toggle.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg, border := c.Background, c.Border
		switch {
		case !canOpen:
			bg = c.BackgroundDisabled
		case d.open:
			border = c.BorderFocus
		case d.toggle.Hovered():
			bg, border = c.BackgroundHover, c.BorderHover
		}
		paintRounded(gtx, gtx.Constraints.Min, gtx.Dp(8), bg, border)

		fg := c.Text
		switch {
		case !canOpen:
			fg = c.TextDisabled
		case current == "":
			fg = c.TextMuted
		}
		return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return s.label(gtx, label, fg)
				}),
				layout.Rigid(layout.Spacer{Width: 6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic, col := s.ChevronDown, c.TextMuted
					if d.open {
						ic, col = s.ChevronUp, c.Accent
					}
					return layoutIcon(gtx, ic, 18, col)
				}),
			)
		})
	})
}

func (d *Dropdown) layoutMenu(gtx layout.Context, s DropdownStyle, current string, options []string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			radius := gtx.Dp(10)
			paintShadow(gtx, gtx.Constraints.Min, radius)
			paintRounded(gtx, gtx.Constraints.Min, radius, s.Colors.Menu, s.Colors.MenuBorder)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, len(options))
				for _, opt := range options {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return d.layoutItem(gtx, s, d.item(opt), opt, opt == current)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		},
	)
}

func (d *Dropdown) layoutItem(gtx layout.Context, s DropdownStyle, click *widget.Clickable, label string, selected bool) layout.Dimensions {
	c := s.Colors
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				var bg color.NRGBA
				switch {
				case click.Hovered():
					bg = c.ItemHover
				case selected:
					bg = c.AccentSoft
				}
				paintRounded(gtx, gtx.Constraints.Min, gtx.Dp(6), bg, color.NRGBA{})
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				fg := c.Text
				if selected {
					fg = c.Accent
				}
				return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return s.label(gtx, label, fg)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !selected {
								sz := gtx.Dp(16)
								return layout.Dimensions{Size: image.Pt(sz, sz)}
							}
							return layoutIcon(gtx, s.Check, 16, c.Accent)
						}),
					)
				})
			},
		)
	})
}

func (s DropdownStyle) label(gtx layout.Context, txt string, c color.NRGBA) layout.Dimensions {
	size := s.TextSize
	if size == 0 {
		size = 13
	}
	l := material.Label(s.Theme, size, txt)
	l.Color = c
	l.Font.Weight = font.Medium
	l.MaxLines = 1
	return l.Layout(gtx)
}

func layoutIcon(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	sz := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(sz, sz))
	if ic == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	return ic.Layout(gtx, c)
}

func paintRounded(gtx layout.Context, size image.Point, radius int, bg, border color.NRGBA) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	radius = min(radius, size.X/2, size.Y/2)
	rr := clip.UniformRRect(image.Rectangle{Max: size}, radius)
	if bg.A > 0 {
		func() {
			defer rr.Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, bg)
		}()
	}
	if border.A > 0 {
		func() {
			defer clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op().Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, border)
		}()
	}
}

func paintShadow(gtx layout.Context, size image.Point, radius int) {
	offsetY := gtx.Dp(2)
	for i := 1; i <= 4; i++ {
		spread := gtx.Dp(unit.Dp(float32(i) * 1.5))
		r := image.Rect(-spread, -spread+offsetY, size.X+spread, size.Y+spread+offsetY)
		func() {
			defer clip.UniformRRect(r, radius+spread).Push(gtx.Ops).Pop()
			paint.Fill(gtx.Ops, color.NRGBA{A: 0x14})
		}()
	}
}

func orDp(v, fallback unit.Dp) unit.Dp {
	if v == 0 {
		return fallback
	}
	return v
}
