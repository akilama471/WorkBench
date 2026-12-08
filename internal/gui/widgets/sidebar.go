package widgets

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// SidebarColors defines every color used by a Sidebar.
type SidebarColors struct {
	Background   color.NRGBA
	Border       color.NRGBA
	BrandBg      color.NRGBA
	BrandFg      color.NRGBA
	Text         color.NRGBA
	TextMuted    color.NRGBA
	ActiveBg     color.NRGBA
	HoverBg      color.NRGBA
	Accent       color.NRGBA
	FooterBg     color.NRGBA
	FooterBorder color.NRGBA
}

// SidebarStyle configures the appearance and branding of a Sidebar.
type SidebarStyle struct {
	Theme         *material.Theme
	Colors        SidebarColors
	Width         unit.Dp
	BrandIcon     *widget.Icon
	BrandTitle    string
	BrandSubtitle string
	SectionLabel  string
}

// SidebarItem represents a single navigation entry in a Sidebar.
type SidebarItem struct {
	ID           int
	Title        string
	Icon         *widget.Icon
	DividerAfter bool
}

// SidebarFooter holds optional status lines rendered at the bottom of a Sidebar.
type SidebarFooter struct {
	Label     string
	Primary   string
	Secondary string
}

// Sidebar is a reusable vertical navigation rail. The zero value is ready to use.
type Sidebar struct {
	clicks map[int]*widget.Clickable
}

// Update processes navigation item clicks and returns the selected item ID, if any.
func (sb *Sidebar) Update(gtx layout.Context, items []SidebarItem) (int, bool) {
	for _, it := range items {
		if sb.click(it.ID).Clicked(gtx) {
			return it.ID, true
		}
	}
	return 0, false
}

// Layout draws the full-height sidebar with brand header, navigation items, and footer.
func (sb *Sidebar) Layout(gtx layout.Context, s SidebarStyle, items []SidebarItem, activeID int, footer SidebarFooter) layout.Dimensions {
	width := gtx.Dp(orDp(s.Width, 232))
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width

	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			sz := gtx.Constraints.Min
			fillRect(gtx, image.Rectangle{Max: sz}, s.Colors.Background)
			fillRect(gtx, image.Rect(sz.X-gtx.Dp(1), 0, sz.X, sz.Y), s.Colors.Border)
			return layout.Dimensions{Size: sz}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			return layout.Inset{Top: 22, Bottom: 20, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return sb.layoutBrand(gtx, s)
					}),
					layout.Rigid(layout.Spacer{Height: 28}.Layout),
				}
				if s.SectionLabel != "" {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := sidebarText(s.Theme, 10, font.Bold, s.Colors.TextMuted, s.SectionLabel)
							l.MaxLines = 1
							return l.Layout(gtx)
						})
					}))
				}
				for _, it := range items {
					it := it
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return sb.layoutItem(gtx, s, sb.click(it.ID), it, it.ID == activeID)
					}))
					if it.DividerAfter {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 8, Bottom: 10, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								h := gtx.Dp(1)
								w := gtx.Constraints.Max.X
								fillRect(gtx, image.Rect(0, 0, w, h), s.Colors.Border)
								return layout.Dimensions{Size: image.Pt(w, h)}
							})
						}))
					}
				}
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}))
				if footer.Label != "" || footer.Primary != "" || footer.Secondary != "" {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return sb.layoutFooter(gtx, s, footer)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		},
	)
}

func (sb *Sidebar) click(id int) *widget.Clickable {
	if sb.clicks == nil {
		sb.clicks = make(map[int]*widget.Clickable)
	}
	c, ok := sb.clicks[id]
	if !ok {
		c = new(widget.Clickable)
		sb.clicks[id] = c
	}
	return c
}

func (sb *Sidebar) layoutBrand(gtx layout.Context, s SidebarStyle) layout.Dimensions {
	c := s.Colors
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Dp(38)
			gtx.Constraints = layout.Exact(image.Pt(sz, sz))
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					paintRounded(gtx, gtx.Constraints.Min, gtx.Dp(10), c.BrandBg, color.NRGBA{})
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutIcon(gtx, s.BrandIcon, 19, c.BrandFg)
					})
				},
			)
		}),
		layout.Rigid(layout.Spacer{Width: 11}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := sidebarText(s.Theme, 15, font.Bold, c.Text, s.BrandTitle)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if s.BrandSubtitle == "" {
						return layout.Dimensions{}
					}
					l := sidebarText(s.Theme, 10, font.Normal, c.TextMuted, s.BrandSubtitle)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		}),
	)
}

func (sb *Sidebar) layoutItem(gtx layout.Context, s SidebarStyle, click *widget.Clickable, item SidebarItem, selected bool) layout.Dimensions {
	c := s.Colors
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					var bg color.NRGBA
					switch {
					case selected:
						bg = c.ActiveBg
					case click.Hovered():
						bg = c.HoverBg
					}
					paintRounded(gtx, gtx.Constraints.Min, gtx.Dp(9), bg, color.NRGBA{})
					if selected {
						h := gtx.Constraints.Min.Y
						bar := image.Rect(0, h/4, gtx.Dp(3), h-h/4)
						func() {
							defer clip.UniformRRect(bar, gtx.Dp(2)).Push(gtx.Ops).Pop()
							paint.Fill(gtx.Ops, c.Accent)
						}()
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					fg := c.TextMuted
					iconFg := c.TextMuted
					if selected {
						fg = c.Text
						iconFg = c.Accent
					}
					return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layoutIcon(gtx, item.Icon, 18, iconFg)
							}),
							layout.Rigid(layout.Spacer{Width: 12}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := sidebarText(s.Theme, 13, font.Medium, fg, item.Title)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					})
				},
			)
		})
	})
}

func (sb *Sidebar) layoutFooter(gtx layout.Context, s SidebarStyle, f SidebarFooter) layout.Dimensions {
	c := s.Colors
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			paintRounded(gtx, gtx.Constraints.Min, gtx.Dp(10), c.FooterBg, c.FooterBorder)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := sidebarText(s.Theme, 9, font.Bold, c.TextMuted, f.Label)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 7}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := sidebarText(s.Theme, 11, font.Medium, c.Text, f.Primary)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := sidebarMono(s.Theme, 10, c.TextMuted, f.Secondary)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			})
		},
	)
}

func sidebarText(th *material.Theme, size unit.Sp, weight font.Weight, c color.NRGBA, txt string) material.LabelStyle {
	l := material.Label(th, size, txt)
	l.Color = c
	l.Font.Weight = weight
	return l
}

func sidebarMono(th *material.Theme, size unit.Sp, c color.NRGBA, txt string) material.LabelStyle {
	l := sidebarText(th, size, font.Normal, c, txt)
	l.Font.Typeface = "Go Mono"
	return l
}

func fillRect(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if c.A == 0 || r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, c)
}
