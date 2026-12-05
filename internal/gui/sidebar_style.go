package gui

import (
	"gioui.org/widget/material"

	"github.com/akilama471/WorkBench/internal/gui/widgets"
)

// newSidebarStyle maps the application palette onto the reusable sidebar widget.
func newSidebarStyle(th *material.Theme, icons iconSet) widgets.SidebarStyle {
	return widgets.SidebarStyle{
		Theme:         th,
		Width:         232,
		BrandIcon:     icons.computer,
		BrandTitle:    "WorkBench",
		BrandSubtitle: "Local dev stack",
		SectionLabel:  "WORKSPACE",
		Colors: widgets.SidebarColors{
			Background:   pal.Sidebar,
			Border:       pal.Border,
			BrandBg:      pal.Primary,
			BrandFg:      onAccent,
			Text:         pal.SidebarText,
			TextMuted:    pal.SidebarMuted,
			ActiveBg:     pal.SidebarActive,
			HoverBg:      withAlpha(pal.SidebarActive, 0x99),
			Accent:       pal.Primary,
			FooterBg:     pal.SidebarActive,
			FooterBorder: pal.Border,
		},
	}
}
