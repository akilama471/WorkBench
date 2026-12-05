package gui

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	mdicons "golang.org/x/exp/shiny/materialdesign/icons"
)

var (
	white       = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	transparent = color.NRGBA{}
)

const (
	fontNormal   = font.Normal
	fontMedium   = font.Medium
	fontSemiBold = font.SemiBold
	fontBold     = font.Bold
)

type palette struct {
	Canvas        color.NRGBA
	Surface       color.NRGBA
	SurfaceMuted  color.NRGBA
	Border        color.NRGBA
	BorderStrong  color.NRGBA
	Text          color.NRGBA
	TextMuted     color.NRGBA
	Sidebar       color.NRGBA
	SidebarText   color.NRGBA
	SidebarMuted  color.NRGBA
	SidebarActive color.NRGBA
	Primary       color.NRGBA
	PrimaryHover  color.NRGBA
	PrimarySoft   color.NRGBA
	Success       color.NRGBA
	SuccessSoft   color.NRGBA
	Warning       color.NRGBA
	WarningSoft   color.NRGBA
	Danger        color.NRGBA
	DangerSoft    color.NRGBA
	Input         color.NRGBA
}

// Dark theme base colors. Soft variants are opaque tints of the accent over
// the surface so they stay readable when layered (e.g. toasts over content).
const (
	hexSurface = 0x14171F
	hexPrimary = 0x7C8CFF
	hexSuccess = 0x34D399
	hexWarning = 0xFBBF24
	hexDanger  = 0xF87171
	hexViolet  = 0xA78BFA
	hexCyan    = 0x22D3EE
)

func softOf(hex uint32) color.NRGBA {
	return mix(rgb(hexSurface), rgb(hex), 0.16)
}

var pal = palette{
	Canvas:        rgb(0x0C0E13),
	Surface:       rgb(hexSurface),
	SurfaceMuted:  rgb(0x1B1F29),
	Border:        rgb(0x252A36),
	BorderStrong:  rgb(0x343A48),
	Text:          rgb(0xE7E9EF),
	TextMuted:     rgb(0x8A92A6),
	Sidebar:       rgb(0x161A24),
	SidebarText:   rgb(0xE7E9EF),
	SidebarMuted:  rgb(0x9AA2B5),
	SidebarActive: rgb(0x242A3A),
	Primary:       rgb(hexPrimary),
	PrimaryHover:  rgb(0x96A2FF),
	PrimarySoft:   softOf(hexPrimary),
	Success:       rgb(hexSuccess),
	SuccessSoft:   softOf(hexSuccess),
	Warning:       rgb(hexWarning),
	WarningSoft:   softOf(hexWarning),
	Danger:        rgb(hexDanger),
	DangerSoft:    softOf(hexDanger),
	Input:         rgb(0x0F1117),
}

// onAccent is the foreground used on solid accent fills.
var onAccent = rgb(0x0C0E13)

type iconSet struct {
	dashboard *widget.Icon
	services  *widget.Icon
	projects  *widget.Icon
	runtime   *widget.Icon
	logs      *widget.Icon
	settings  *widget.Icon

	play     *widget.Icon
	stop     *widget.Icon
	refresh  *widget.Icon
	add      *widget.Icon
	trash    *widget.Icon
	search   *widget.Icon
	info     *widget.Icon
	check    *widget.Icon
	warning  *widget.Icon
	err      *widget.Icon
	power    *widget.Icon
	storage  *widget.Icon
	folder   *widget.Icon
	code     *widget.Icon
	computer *widget.Icon

	chevronDown *widget.Icon
	chevronUp   *widget.Icon
	tick        *widget.Icon
}

func loadIcons() iconSet {
	return iconSet{
		dashboard: mustIcon(mdicons.ActionDashboard),
		services:  mustIcon(mdicons.HardwareComputer),
		projects:  mustIcon(mdicons.FileFolder),
		runtime:   mustIcon(mdicons.ActionCode),
		logs:      mustIcon(mdicons.ActionList),
		settings:  mustIcon(mdicons.ActionSettings),

		play:     mustIcon(mdicons.AVPlayArrow),
		stop:     mustIcon(mdicons.AVStop),
		refresh:  mustIcon(mdicons.NavigationRefresh),
		add:      mustIcon(mdicons.ContentAdd),
		trash:    mustIcon(mdicons.ActionDelete),
		search:   mustIcon(mdicons.ActionSearch),
		info:     mustIcon(mdicons.ActionInfo),
		check:    mustIcon(mdicons.ActionCheckCircle),
		warning:  mustIcon(mdicons.AlertWarning),
		err:      mustIcon(mdicons.AlertError),
		power:    mustIcon(mdicons.ActionPowerSettingsNew),
		storage:  mustIcon(mdicons.DeviceStorage),
		folder:   mustIcon(mdicons.FileFolder),
		code:     mustIcon(mdicons.ActionCode),
		computer: mustIcon(mdicons.HardwareComputer),

		chevronDown: mustIcon(mdicons.NavigationExpandMore),
		chevronUp:   mustIcon(mdicons.NavigationExpandLess),
		tick:        mustIcon(mdicons.NavigationCheck),
	}
}

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

func newMaterialTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.TextSize = 15
	th.Face = "Go"
	th.Palette = material.Palette{
		Bg:         pal.Canvas,
		Fg:         pal.Text,
		ContrastBg: pal.Primary,
		ContrastFg: white,
	}
	return th
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{
		R: uint8(hex >> 16),
		G: uint8(hex >> 8),
		B: uint8(hex),
		A: 0xFF,
	}
}

func rgba(hex uint32, a uint8) color.NRGBA {
	c := rgb(hex)
	c.A = a
	return c
}

// mix blends a towards b by t (0 returns a, 1 returns b).
func mix(a, b color.NRGBA, t float32) color.NRGBA {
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

// shade darkens (factor < 1) or lightens (factor > 1) a color.
func shade(c color.NRGBA, factor float32) color.NRGBA {
	clamp := func(v float32) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	return color.NRGBA{
		R: clamp(float32(c.R) * factor),
		G: clamp(float32(c.G) * factor),
		B: clamp(float32(c.B) * factor),
		A: c.A,
	}
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

func textStyle(th *material.Theme, size unit.Sp, weight font.Weight, c color.NRGBA, txt string) material.LabelStyle {
	l := material.Label(th, size, txt)
	l.Color = c
	l.Font.Weight = weight
	return l
}

func monoStyle(th *material.Theme, size unit.Sp, c color.NRGBA, txt string) material.LabelStyle {
	l := textStyle(th, size, font.Normal, c, txt)
	l.Font.Typeface = "Go Mono"
	return l
}
