package customeWidgets

import (
	"image"
	"image/color"
	"log"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type SquareButton struct {
	Click widget.Clickable
	Text  string
	Color color.NRGBA
	Size  unit.Dp
}

func (b *SquareButton) Layout(
	gtx layout.Context,
	th *material.Theme,
) layout.Dimensions {
	size := gtx.Dp(b.Size)

	// Enforce a 1:1 aspect ratio.
	gtx.Constraints = layout.Exact(image.Pt(size, size))

	btn := material.Button(th, &b.Click, b.Text)
	btn.Background = b.Color

	dims := btn.Layout(gtx)

	// Ensure the reported size remains square.
	dims.Size = image.Pt(size, size)
	return dims
}

func main() {
	var button SquareButton

	button.Text = "Click Me"
	button.Color = color.NRGBA{
		R: 37, G: 99, B: 235, A: 255,
	}
	button.Size = 100

	// In your Gio event loop, call:
	// button.Layout(gtx, th)
	//
	// Then check button.Click.Clicked() in your
	// frame loop to handle the click.

	log.Println("SquareButton component initialized")
}
