package widgets

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// ButtonKind selects the visual style of a Button.
type ButtonKind int

const (
	ButtonPrimary ButtonKind = iota
	ButtonSecondary
	ButtonGhost
	ButtonDanger
	ButtonDangerGhost
)

// ButtonSize selects the dimensions and typography of a Button.
type ButtonSize int

const (
	ButtonRegular ButtonSize = iota
	ButtonSmall
)

// ButtonVariant defines the colors for a single ButtonKind across states.
type ButtonVariant struct {
	Background        color.NRGBA
	BackgroundHover   color.NRGBA
	BackgroundPressed color.NRGBA
	Foreground        color.NRGBA
	ForegroundHover   color.NRGBA
	Border            color.NRGBA
	BorderHover       color.NRGBA
}

// ButtonStyle configures the appearance of buttons across the application.
type ButtonStyle struct {
	Theme       *material.Theme
	Primary     ButtonVariant
	Secondary   ButtonVariant
	Ghost       ButtonVariant
	Danger      ButtonVariant
	DangerGhost ButtonVariant
	// DisabledSurface is blended into colors when a button is disabled.
	DisabledSurface color.NRGBA
}

// Button is a reusable clickable button widget. The zero value is ready to use.
type Button struct {
	Clickable widget.Clickable
}

// Clicked reports whether the button was clicked since the last frame.
func (b *Button) Clicked(gtx layout.Context) bool {
	return b.Clickable.Clicked(gtx)
}

// Layout draws a regular-sized button.
func (b *Button) Layout(gtx layout.Context, s ButtonStyle, label string, kind ButtonKind, enabled bool) layout.Dimensions {
	return LayoutButton(gtx, s, &b.Clickable, label, nil, kind, ButtonRegular, enabled)
}

// LayoutSmall draws a compact button.
func (b *Button) LayoutSmall(gtx layout.Context, s ButtonStyle, label string, kind ButtonKind, enabled bool) layout.Dimensions {
	return LayoutButton(gtx, s, &b.Clickable, label, nil, kind, ButtonSmall, enabled)
}

// LayoutWithIcon draws a regular-sized button with a leading icon.
func (b *Button) LayoutWithIcon(gtx layout.Context, s ButtonStyle, label string, ic *widget.Icon, kind ButtonKind, enabled bool) layout.Dimensions {
	return LayoutButton(gtx, s, &b.Clickable, label, ic, kind, ButtonRegular, enabled)
}

// LayoutButton renders a button backed by an existing widget.Clickable.
// Passing a nil icon renders a text-only button.
func LayoutButton(gtx layout.Context, s ButtonStyle, click *widget.Clickable, label string, ic *widget.Icon, kind ButtonKind, size ButtonSize, enabled bool) layout.Dimensions {
	minH := unit.Dp(34)
	radius := unit.Dp(8)
	textSize := unit.Sp(13)
	pad := layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 14}
	iconSize := unit.Dp(16)
	if size == ButtonSmall {
		minH = unit.Dp(30)
		radius = unit.Dp(7)
		textSize = unit.Sp(12)
		pad = layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 10}
		iconSize = unit.Dp(14)
	}

	h := gtx.Dp(minH)
	if gtx.Constraints.Max.Y > 0 && h > gtx.Constraints.Max.Y {
		h = gtx.Constraints.Max.Y
	}
	gtx.Constraints.Min.Y = h
	gtx.Constraints.Max.Y = h

	if !enabled {
		gtx = gtx.Disabled()
	}

	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hovered := click.Hovered() || gtx.Focused(click)
		pressed := click.Pressed()
		bg, fg, border := s.resolveColors(kind, enabled, hovered, pressed)

		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				paintRounded(gtx, gtx.Constraints.Min, gtx.Dp(radius), bg, border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return pad.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if ic == nil {
						return buttonLabel(s.Theme, textSize, fg, label).Layout(gtx)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layoutIcon(gtx, ic, iconSize, fg)
						}),
						layout.Rigid(layout.Spacer{Width: 6}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return buttonLabel(s.Theme, textSize, fg, label).Layout(gtx)
						}),
					)
				})
			},
		)
	})
}

func buttonLabel(th *material.Theme, size unit.Sp, c color.NRGBA, txt string) material.LabelStyle {
	l := material.Label(th, size, txt)
	l.Color = c
	l.Font.Weight = font.Medium
	l.MaxLines = 1
	return l
}

func (s ButtonStyle) variant(kind ButtonKind) ButtonVariant {
	switch kind {
	case ButtonPrimary:
		return s.Primary
	case ButtonSecondary:
		return s.Secondary
	case ButtonGhost:
		return s.Ghost
	case ButtonDanger:
		return s.Danger
	case ButtonDangerGhost:
		return s.DangerGhost
	default:
		return s.Secondary
	}
}

func (s ButtonStyle) resolveColors(kind ButtonKind, enabled, hovered, pressed bool) (bg, fg, border color.NRGBA) {
	v := s.variant(kind)
	bg = v.Background
	fg = v.Foreground
	border = v.Border

	if enabled {
		switch {
		case pressed && v.BackgroundPressed.A > 0:
			bg = v.BackgroundPressed
		case hovered && v.BackgroundHover.A > 0:
			bg = v.BackgroundHover
		}
		if hovered && v.ForegroundHover.A > 0 {
			fg = v.ForegroundHover
		}
		if hovered && v.BorderHover.A > 0 {
			border = v.BorderHover
		}
		return bg, fg, border
	}

	if bg.A > 0 {
		bg = mixColor(bg, s.DisabledSurface, 0.55)
	}
	fg = mixColor(fg, s.DisabledSurface, 0.55)
	if border.A > 0 {
		border = mixColor(border, s.DisabledSurface, 0.4)
	}
	return bg, fg, border
}

func mixColor(a, b color.NRGBA, t float32) color.NRGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.NRGBA{
		R: uint8(float32(a.R)*(1-t) + float32(b.R)*t),
		G: uint8(float32(a.G)*(1-t) + float32(b.G)*t),
		B: uint8(float32(a.B)*(1-t) + float32(b.B)*t),
		A: uint8(float32(a.A)*(1-t) + float32(b.A)*t),
	}
}

// Keep image import used when callers pass layout constraints.
var _ = image.Pt
