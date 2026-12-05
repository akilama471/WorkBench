package gui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/akilama471/WorkBench/internal/gui/widgets"
)

type buttonKind = widgets.ButtonKind

const (
	btnPrimary     = widgets.ButtonPrimary
	btnSecondary   = widgets.ButtonSecondary
	btnGhost       = widgets.ButtonGhost
	btnDanger      = widgets.ButtonDanger
	btnDangerGhost = widgets.ButtonDangerGhost
)

type pillKind int

const (
	pillNeutral pillKind = iota
	pillSuccess
	pillWarning
	pillDanger
	pillInfo
)

type toastKind int

const (
	toastSuccess toastKind = iota
	toastInfo
	toastWarning
	toastError
)

type toastState struct {
	kind toastKind
	text string
	at   time.Time
}

func (ui *UI) txt(size unit.Sp, weight font.Weight, c color.NRGBA, s string) material.LabelStyle {
	return textStyle(ui.theme, size, weight, c, s)
}

func (ui *UI) mono(size unit.Sp, c color.NRGBA, s string) material.LabelStyle {
	return monoStyle(ui.theme, size, c, s)
}

func (ui *UI) sectionLabel(s string) material.LabelStyle {
	l := ui.txt(10, font.Bold, pal.TextMuted, s)
	l.MaxLines = 1
	return l
}

func hSpacer(dp unit.Dp) layout.Widget {
	return layout.Spacer{Width: dp}.Layout
}

func vSpacer(dp unit.Dp) layout.Widget {
	return layout.Spacer{Height: dp}.Layout
}

func imagePt(x, y int) image.Point {
	return image.Pt(x, y)
}

func fillRectAt(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if c.A == 0 || r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, c)
}

func (ui *UI) divider(gtx layout.Context) layout.Dimensions {
	height := gtx.Dp(1)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	size := image.Pt(gtx.Constraints.Min.X, height)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, pal.Border)
	return layout.Dimensions{Size: size}
}

func paintRounded(gtx layout.Context, radius int, bg, border color.NRGBA) {
	size := gtx.Constraints.Min
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	// Guard against unbounded constraints leaking into a rounded rect: a
	// background sized to Gio's infinity constant makes the path stroker loop
	// for a very long time while allocating unboundedly.
	const saneMax = 32768
	if size.X > saneMax || size.Y > saneMax {
		return
	}
	if radius > size.X/2 {
		radius = size.X / 2
	}
	if radius > size.Y/2 {
		radius = size.Y / 2
	}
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

// surface draws a rounded, optionally bordered panel sized to its content.
func (ui *UI) surface(gtx layout.Context, bg, border color.NRGBA, radius unit.Dp, pad layout.Inset, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			paintRounded(gtx, gtx.Dp(radius), bg, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return pad.Layout(gtx, content)
		},
	)
}

func (ui *UI) card(gtx layout.Context, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return ui.surface(gtx, pal.Surface, pal.Border, 14, layout.UniformInset(unit.Dp(20)), content)
}

func (ui *UI) cardMuted(gtx layout.Context, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return ui.surface(gtx, pal.SurfaceMuted, transparent, 12, layout.UniformInset(unit.Dp(16)), content)
}

func (ui *UI) button(gtx layout.Context, click *widget.Clickable, label string, kind buttonKind, enabled bool) layout.Dimensions {
	return widgets.LayoutButton(gtx, ui.buttonStyle, click, label, nil, kind, widgets.ButtonRegular, enabled)
}

func (ui *UI) smallButton(gtx layout.Context, click *widget.Clickable, label string, kind buttonKind, enabled bool) layout.Dimensions {
	return widgets.LayoutButton(gtx, ui.buttonStyle, click, label, nil, kind, widgets.ButtonSmall, enabled)
}

func (ui *UI) chip(gtx layout.Context, click *widget.Clickable, label string, selected bool) layout.Dimensions {
	kind := btnSecondary
	if selected {
		kind = btnPrimary
	}
	return ui.smallButton(gtx, click, label, kind, true)
}

func (ui *UI) toggle(gtx layout.Context, value *widget.Bool, label string) layout.Dimensions {
	cb := material.CheckBox(ui.theme, value, label)
	cb.Color = pal.Text
	cb.IconColor = pal.Primary
	cb.TextSize = 13
	return cb.Layout(gtx)
}

func (ui *UI) iconButton(gtx layout.Context, click *widget.Clickable, ic *widget.Icon, fg color.NRGBA, enabled bool) layout.Dimensions {
	size := gtx.Dp(32)
	gtx.Constraints.Min = image.Pt(size, size)
	gtx.Constraints.Max = gtx.Constraints.Min
	if !enabled {
		gtx = gtx.Disabled()
	}
	iconColor := fg
	if !enabled {
		iconColor = mix(fg, pal.Surface, 0.55)
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				bg := transparent
				if click.Hovered() && enabled {
					bg = pal.SurfaceMuted
				}
				paintRounded(gtx, gtx.Dp(8), bg, transparent)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(18)
					gtx.Constraints.Min = image.Pt(sz, sz)
					gtx.Constraints.Max = gtx.Constraints.Min
					return ic.Layout(gtx, iconColor)
				})
			},
		)
	})
}

func (ui *UI) iconBadge(gtx layout.Context, ic *widget.Icon, size unit.Dp, fg, bg color.NRGBA) layout.Dimensions {
	sz := gtx.Dp(size)
	gtx.Constraints.Min = image.Pt(sz, sz)
	gtx.Constraints.Max = gtx.Constraints.Min
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			paintRounded(gtx, gtx.Dp(10), bg, transparent)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				iconSize := int(float32(sz) * 0.5)
				gtx.Constraints.Min = image.Pt(iconSize, iconSize)
				gtx.Constraints.Max = gtx.Constraints.Min
				return ic.Layout(gtx, fg)
			})
		},
	)
}

func paintDot(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	d := gtx.Dp(size)
	gtx.Constraints.Min = image.Pt(d, d)
	gtx.Constraints.Max = gtx.Constraints.Min
	defer clip.Ellipse(image.Rectangle{Max: gtx.Constraints.Min}).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, c)
	return layout.Dimensions{Size: gtx.Constraints.Min}
}

func pillColors(kind pillKind) (bg, fg color.NRGBA) {
	switch kind {
	case pillSuccess:
		return pal.SuccessSoft, pal.Success
	case pillWarning:
		return pal.WarningSoft, pal.Warning
	case pillDanger:
		return pal.DangerSoft, pal.Danger
	case pillInfo:
		return pal.PrimarySoft, pal.Primary
	default:
		return pal.SurfaceMuted, pal.TextMuted
	}
}

func (ui *UI) pill(gtx layout.Context, kind pillKind, label string) layout.Dimensions {
	bg, fg := pillColors(kind)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			radius := gtx.Constraints.Min.Y / 2
			paintRounded(gtx, radius, bg, transparent)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4, Bottom: 4, Left: 9, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return paintDot(gtx, 6, fg)
					}),
					layout.Rigid(hSpacer(6)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(11, font.Medium, fg, label)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			})
		},
	)
}

func statusPillKind(status string) pillKind {
	switch status {
	case "Running":
		return pillSuccess
	case "Starting", "Stopping":
		return pillWarning
	case "Error":
		return pillDanger
	case "Not installed":
		return pillNeutral
	default:
		return pillNeutral
	}
}

func (ui *UI) pageHeader(gtx layout.Context, title, subtitle string, actions layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.txt(25, font.Bold, pal.Text, title)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if subtitle == "" {
						return layout.Dimensions{}
					}
					return vSpacer(5)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if subtitle == "" {
						return layout.Dimensions{}
					}
					l := ui.txt(13, font.Normal, pal.TextMuted, subtitle)
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if actions == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 24}.Layout(gtx, actions)
		}),
	)
}

func (ui *UI) textField(gtx layout.Context, ed *widget.Editor, hint string, ic *widget.Icon) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(38)
	border := pal.Border
	if gtx.Focused(ed) {
		border = pal.Primary
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			paintRounded(gtx, gtx.Dp(8), pal.Input, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if ic == nil {
							return layout.Dimensions{}
						}
						sz := gtx.Dp(17)
						gtx.Constraints.Min = image.Pt(sz, sz)
						gtx.Constraints.Max = gtx.Constraints.Min
						return ic.Layout(gtx, pal.TextMuted)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if ic == nil {
							return layout.Dimensions{}
						}
						return hSpacer(8)(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						e := material.Editor(ui.theme, ed, hint)
						e.TextSize = 13
						e.Color = pal.Text
						e.HintColor = pal.TextMuted
						return e.Layout(gtx)
					}),
				)
			})
		},
	)
}

func (ui *UI) emptyState(gtx layout.Context, ic *widget.Icon, title, body string, action layout.Widget) layout.Dimensions {
	return layout.Inset{Top: 40, Bottom: 40, Left: 24, Right: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.iconBadge(gtx, ic, 52, pal.Primary, pal.PrimarySoft)
			}),
			layout.Rigid(vSpacer(16)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(16, font.SemiBold, pal.Text, title)
				l.Alignment = text.Middle
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
			layout.Rigid(vSpacer(6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if body == "" {
					return layout.Dimensions{}
				}
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(460))
				l := ui.txt(13, font.Normal, pal.TextMuted, body)
				l.Alignment = text.Middle
				l.MaxLines = 3
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if action == nil {
					return layout.Dimensions{}
				}
				return vSpacer(18)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if action == nil {
					return layout.Dimensions{}
				}
				return action(gtx)
			}),
		)
	})
}

func (ui *UI) loadingView(gtx layout.Context, label string) layout.Dimensions {
	return layout.Inset{Top: 48, Bottom: 48}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.Loader(ui.theme).Layout(gtx)
			}),
			layout.Rigid(vSpacer(10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(13, font.Normal, pal.TextMuted, label)
				l.Alignment = text.Middle
				return l.Layout(gtx)
			}),
		)
	})
}

func (ui *UI) toastView(gtx layout.Context) layout.Dimensions {
	if ui.toast == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	if time.Since(ui.toast.at) > 5*time.Second {
		ui.toast = nil
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}

	var bg, fg color.NRGBA
	var ic *widget.Icon
	switch ui.toast.kind {
	case toastSuccess:
		bg, fg, ic = pal.SuccessSoft, pal.Success, ui.icons.check
	case toastWarning:
		bg, fg, ic = pal.WarningSoft, pal.Warning, ui.icons.warning
	case toastError:
		bg, fg, ic = pal.DangerSoft, pal.Danger, ui.icons.err
	default:
		bg, fg, ic = pal.PrimarySoft, pal.Primary, ui.icons.info
	}

	return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Right: 24, Bottom: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(440))
				return ui.surface(gtx, bg, mix(fg, pal.Surface, 0.55), 12, layout.Inset{Top: 12, Bottom: 12, Left: 14, Right: 16}, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							sz := gtx.Dp(18)
							gtx.Constraints.Min = image.Pt(sz, sz)
							gtx.Constraints.Max = gtx.Constraints.Min
							return ic.Layout(gtx, fg)
						}),
						layout.Rigid(hSpacer(10)),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := ui.txt(13, font.Medium, fg, ui.toast.text)
							l.MaxLines = 4
							return l.Layout(gtx)
						}),
					)
				})
			})
		}),
	)
}
