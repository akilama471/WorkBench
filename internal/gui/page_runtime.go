package gui

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type runtimeUI struct {
	list         widget.List
	refresh      widget.Clickable
	activate     map[string]*widget.Clickable
	openSettings widget.Clickable
}

func (p *runtimeUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.activate = make(map[string]*widget.Clickable)
}

func (p *runtimeUI) clicks(gtx layout.Context, ui *UI) {
	if p.refresh.Clicked(gtx) {
		ui.request("refresh:runtime", func(c *controller) *outcome {
			c.refreshStatuses()
			c.refreshVersions()
			return nil
		})
	}
	if p.openSettings.Clicked(gtx) {
		ui.goTo(pageSettings)
	}
	for _, version := range ui.snap.PHPVersions {
		version := version
		if clickFor(p.activate, version).Clicked(gtx) && version != ui.snap.PHP {
			ui.request("php:switch:"+version, func(c *controller) *outcome {
				return c.switchPHP(version)
			})
		}
	}
}

func (p *runtimeUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Runtime", "Choose the PHP version used by the local stack.", func(gtx layout.Context) layout.Dimensions {
				return ui.button(gtx, &p.refresh, "Refresh", btnSecondary, !ui.busy["refresh:runtime"])
			})
		}),
		layout.Rigid(vSpacer(20)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if !ui.snap.VersionsLoaded && !ui.snap.StatusLoaded {
				return ui.loadingView(gtx, "Reading installed runtimes…")
			}
			return material.List(ui.theme, &p.list).Layout(gtx, 2, func(gtx layout.Context, index int) layout.Dimensions {
				switch index {
				case 0:
					return p.activeCard(gtx, ui)
				default:
					return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return p.versionsCard(gtx, ui)
					})
				}
			})
		}),
	)
}

func (p *runtimeUI) activeCard(gtx layout.Context, ui *UI) layout.Dimensions {
	version := ui.snap.PHP
	if version == "" {
		version = "not configured"
	}

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.iconBadge(gtx, ui.icons.code, 48, rgb(hexViolet), softOf(hexViolet))
			}),
			layout.Rigid(hSpacer(16)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(10, fontBold, pal.TextMuted, "ACTIVE PHP RUNTIME")
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(vSpacer(5)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(24, fontBold, pal.Text, version)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(vSpacer(4)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(12, fontNormal, pal.TextMuted, "Used by Apache and the WorkBench command line.")
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kind := pillNeutral
				label := "Not configured"
				if ui.snap.PHP != "" {
					kind = pillSuccess
					label = "Active"
				}
				return ui.pill(gtx, kind, label)
			}),
		)
	})
}

func (p *runtimeUI) versionsCard(gtx layout.Context, ui *UI) layout.Dimensions {
	versions := ui.snap.PHPVersions

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.txt(17, fontSemiBold, pal.Text, "Installed PHP versions").Layout(gtx)
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.pill(gtx, pillInfo, fmt.Sprintf("%d", len(versions)))
					}),
				)
			}),
			layout.Rigid(vSpacer(12)),
			layout.Rigid(ui.divider),
			layout.Rigid(vSpacer(8)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !ui.snap.VersionsLoaded {
					return ui.loadingView(gtx, "Scanning PHP runtimes…")
				}
				if len(versions) == 0 {
					return ui.emptyState(gtx, ui.icons.code, "No PHP runtime installed", "Install a PHP package from Settings to unlock local PHP execution.", func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.openSettings, "Open Settings", btnPrimary, true)
					})
				}

				children := make([]layout.FlexChild, 0, len(versions)*2)
				for _, version := range versions {
					version := version
					if len(children) > 0 {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, ui.divider)
						}))
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						active := version == ui.snap.PHP
						busy := ui.busy["php:switch:"+version]

						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return ui.iconBadge(gtx, ui.icons.code, 32, pal.Primary, pal.PrimarySoft)
							}),
							layout.Rigid(hSpacer(12)),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := ui.mono(13, pal.Text, "PHP "+version)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if active {
									return ui.pill(gtx, pillSuccess, "Active")
								}
								return ui.smallButton(gtx, clickFor(p.activate, version), "Activate", btnSecondary, !busy)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !busy {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 10}.Layout(gtx, material.Loader(ui.theme).Layout)
							}),
						)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
		)
	})
}
