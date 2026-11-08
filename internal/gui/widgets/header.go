package customeWidgets

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type DashboardHeader struct {
	BtnOptions widget.Clickable
}

func (ui *DashboardHeader) Layout(
	gtx layout.Context,
	th *material.Theme,
) layout.Dimensions {
	// Header height: 64 logical pixels (Dp)
	headerHeight := gtx.Dp(unit.Dp(64))

	// Constrain the header to a fixed height.
	gtx.Constraints = layout.Exact(
		image.Pt(gtx.Constraints.Max.X, headerHeight),
	)

	return layout.Stack{}.Layout(gtx,
		// Background and bottom border
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max

			paint.FillShape(
				gtx.Ops,
				color.NRGBA{R: 245, G: 247, B: 250, A: 255},
				clip.Rect{Max: size}.Op(),
			)

			borderHeight := gtx.Dp(unit.Dp(1))
			paint.FillShape(
				gtx.Ops,
				color.NRGBA{R: 220, G: 225, B: 232, A: 255},
				clip.Rect{
					Min: image.Pt(0, size.Y-borderHeight),
					Max: size,
				}.Op(),
			)

			return layout.Dimensions{Size: size}
		}),

		// Header content
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top:    unit.Dp(12),
				Bottom: unit.Dp(12),
				Left:   unit.Dp(16),
				Right:  unit.Dp(16),
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{
					Axis:      layout.Horizontal,
					Spacing:   layout.SpaceBetween,
					Alignment: layout.Middle,
				}.Layout(gtx,
					layout.Rigid(
						material.H4(th, "WorkBench Dashboard").Layout,
					),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						btn := material.Button(
							th,
							&ui.BtnOptions,
							"Options",
						)
						btn.Background = color.NRGBA{
							R: 37, G: 99, B: 235, A: 255,
						}
						return btn.Layout(gtx)
					}),
				)
			})
		}),
	)
}
