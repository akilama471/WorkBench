package gui

import (
	"gioui.org/widget/material"

	"github.com/akilama471/WorkBench/internal/gui/widgets"
)

// newDropdownStyle maps the application palette onto the reusable dropdown.
func newDropdownStyle(th *material.Theme, icons iconSet) widgets.DropdownStyle {
	return widgets.DropdownStyle{
		Theme:       th,
		ChevronDown: icons.chevronDown,
		ChevronUp:   icons.chevronUp,
		Check:       icons.tick,
		Colors: widgets.DropdownColors{
			Background:         pal.Input,
			BackgroundHover:    mix(pal.Input, pal.Text, 0.03),
			BackgroundDisabled: mix(pal.Input, pal.Surface, 0.5),
			Border:             pal.Border,
			BorderHover:        pal.BorderStrong,
			BorderFocus:        pal.Primary,
			Text:               pal.Text,
			TextMuted:          pal.TextMuted,
			TextDisabled:       mix(pal.TextMuted, pal.Surface, 0.4),
			Accent:             pal.Primary,
			AccentSoft:         pal.PrimarySoft,
			Menu:               pal.SurfaceMuted,
			MenuBorder:         pal.BorderStrong,
			ItemHover:          mix(pal.SurfaceMuted, pal.Text, 0.07),
		},
	}
}
