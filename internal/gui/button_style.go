package gui

import (
	"gioui.org/widget/material"

	"github.com/akilama471/WorkBench/internal/gui/widgets"
)

// newButtonStyle maps the application palette onto the reusable button widget.
func newButtonStyle(th *material.Theme) widgets.ButtonStyle {
	return widgets.ButtonStyle{
		Theme:           th,
		DisabledSurface: pal.Surface,
		Primary: widgets.ButtonVariant{
			Background:        pal.Primary,
			BackgroundHover:   pal.PrimaryHover,
			BackgroundPressed: shade(pal.Primary, 0.88),
			Foreground:        onAccent,
		},
		Secondary: widgets.ButtonVariant{
			Background:        pal.SurfaceMuted,
			BackgroundHover:   mix(pal.SurfaceMuted, pal.Text, 0.06),
			BackgroundPressed: mix(pal.SurfaceMuted, pal.Text, 0.11),
			Foreground:        pal.Text,
			Border:            pal.Border,
			BorderHover:       pal.BorderStrong,
		},
		Ghost: widgets.ButtonVariant{
			Background:        transparent,
			BackgroundHover:   pal.SurfaceMuted,
			BackgroundPressed: mix(pal.SurfaceMuted, pal.Text, 0.08),
			Foreground:        pal.TextMuted,
			ForegroundHover:   pal.Text,
		},
		Danger: widgets.ButtonVariant{
			Background:        pal.DangerSoft,
			BackgroundHover:   mix(pal.DangerSoft, pal.Danger, 0.12),
			BackgroundPressed: mix(pal.DangerSoft, pal.Danger, 0.2),
			Foreground:        pal.Danger,
			Border:            mix(pal.Danger, pal.Surface, 0.6),
		},
		DangerGhost: widgets.ButtonVariant{
			Background:        transparent,
			BackgroundHover:   pal.DangerSoft,
			BackgroundPressed: mix(pal.DangerSoft, pal.Danger, 0.15),
			Foreground:        pal.Danger,
		},
	}
}
