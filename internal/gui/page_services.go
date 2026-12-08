package gui

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/akilama471/WorkBench/internal/gui/widgets"
)

type servicesUI struct {
	list    widget.List
	refresh widget.Clickable

	dropdowns    map[string]*widgets.Dropdown
	startBtns    map[string]*widget.Clickable
	stopBtns     map[string]*widget.Clickable
	restartBtns  map[string]*widget.Clickable
	installBtns  map[string]*widget.Clickable
	configBtns   map[string]*widget.Clickable
	pmaConfigure widget.Clickable
	pmaInstall   widget.Clickable
}

func (p *servicesUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.dropdowns = make(map[string]*widgets.Dropdown)
	p.startBtns = make(map[string]*widget.Clickable)
	p.stopBtns = make(map[string]*widget.Clickable)
	p.restartBtns = make(map[string]*widget.Clickable)
	p.installBtns = make(map[string]*widget.Clickable)
	p.configBtns = make(map[string]*widget.Clickable)
}

func (p *servicesUI) dropdownFor(id string) *widgets.Dropdown {
	d, ok := p.dropdowns[id]
	if !ok {
		d = new(widgets.Dropdown)
		p.dropdowns[id] = d
	}
	return d
}

func (p *servicesUI) clicks(gtx layout.Context, ui *UI) {
	if p.refresh.Clicked(gtx) {
		ui.request("refresh:services", func(c *controller) *outcome {
			c.refreshStatuses()
			c.refreshVersions()
			return nil
		})
	}

	for _, id := range serviceOrder {
		id := id
		info := ui.snap.service(id)

		if chosen, ok := p.dropdownFor(id).Update(gtx, info.Versions); ok && chosen != info.Version {
			ui.request("svc:version:"+id, func(c *controller) *outcome {
				return c.switchVersion(id, chosen)
			})
		}
		if clickFor(p.startBtns, id).Clicked(gtx) {
			ui.request("svc:start:"+id, func(c *controller) *outcome {
				return c.startService(id)
			})
		}
		if clickFor(p.stopBtns, id).Clicked(gtx) {
			ui.request("svc:stop:"+id, func(c *controller) *outcome {
				return c.stopService(id)
			})
		}
		if clickFor(p.restartBtns, id).Clicked(gtx) {
			ui.request("svc:restart:"+id, func(c *controller) *outcome {
				return c.restartService(id)
			})
		}
		if clickFor(p.installBtns, id).Clicked(gtx) {
			ui.install.kind = id
			ui.goTo(pageInstall)
		}
		if clickFor(p.configBtns, id).Clicked(gtx) {
			ui.request("svc:config:"+id, func(c *controller) *outcome {
				return c.openConfig(id)
			})
		}
	}

	for _, id := range runtimeOrder {
		id := id
		rt := ui.snap.runtime(id)
		if chosen, ok := p.dropdownFor("rt:"+id).Update(gtx, rt.Versions); ok && chosen != rt.Active {
			ui.request("rt:use:"+id, func(c *controller) *outcome {
				return c.switchRuntimeVersion(id, chosen)
			})
		}
		if clickFor(p.installBtns, "rt:"+id).Clicked(gtx) {
			ui.install.kind = id
			ui.goTo(pageInstall)
		}
		if clickFor(p.configBtns, "rt:"+id).Clicked(gtx) {
			ui.request("rt:config:"+id, func(c *controller) *outcome {
				return c.openConfig(id)
			})
		}
	}

	if p.pmaConfigure.Clicked(gtx) {
		ui.request("pma:configure", func(c *controller) *outcome {
			return c.configurePhpMyAdmin()
		})
	}
	if p.pmaInstall.Clicked(gtx) {
		ui.install.kind = "phpmyadmin"
		ui.goTo(pageInstall)
	}
	if clickFor(p.configBtns, "phpmyadmin").Clicked(gtx) {
		ui.request("pma:config", func(c *controller) *outcome {
			return c.openConfig("phpmyadmin")
		})
	}
}

func (p *servicesUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Services", "Start, stop and switch runtime versions for the local stack.", func(gtx layout.Context) layout.Dimensions {
				return ui.button(gtx, &p.refresh, "Refresh", btnSecondary, !ui.busy["refresh:services"])
			})
		}),
		layout.Rigid(vSpacer(20)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if !ui.snap.StatusLoaded {
				return ui.loadingView(gtx, "Reading service status…")
			}
			total := len(serviceOrder) + len(runtimeOrder) + 1
			return material.List(ui.theme, &p.list).Layout(gtx, total, func(gtx layout.Context, index int) layout.Dimensions {
				card := func(gtx layout.Context) layout.Dimensions {
					switch {
					case index < len(serviceOrder):
						return p.serviceCard(gtx, ui, serviceOrder[index])
					case index < len(serviceOrder)+len(runtimeOrder):
						return p.runtimeCard(gtx, ui, runtimeOrder[index-len(serviceOrder)])
					default:
						return p.phpMyAdminCard(gtx, ui)
					}
				}
				if index > 0 {
					return layout.Inset{Top: 14}.Layout(gtx, card)
				}
				return card(gtx)
			})
		}),
	)
}

func (p *servicesUI) serviceCard(gtx layout.Context, ui *UI, id string) layout.Dimensions {
	info := ui.snap.service(id)
	status := info.Status
	if !info.Installed {
		status = "Not installed"
	}
	blocked := blockedBy(ui, id)
	fg, bg := serviceAccent(id)

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.iconBadge(gtx, serviceIcon(ui, id), 42, fg, bg)
					}),
					layout.Rigid(hSpacer(14)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(16, fontSemiBold, pal.Text, info.Name)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(vSpacer(3)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(12, fontNormal, pal.TextMuted, serviceMeta(info))
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.pill(gtx, statusPillKind(status), status)
					}),
					layout.Rigid(hSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.iconButton(gtx, clickFor(p.configBtns, id), ui.icons.settings, pal.TextMuted, info.Installed)
					}),
				)
			}),
			layout.Rigid(vSpacer(14)),
			layout.Rigid(ui.divider),
			layout.Rigid(vSpacer(12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if blocked != "" {
					return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sz := gtx.Dp(15)
								gtx.Constraints.Min = imagePt(sz, sz)
								gtx.Constraints.Max = gtx.Constraints.Min
								return ui.icons.warning.Layout(gtx, pal.Warning)
							}),
							layout.Rigid(hSpacer(7)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(11, fontMedium, pal.Warning, "Port 3306 is already held by "+blocked+". Stop it before starting "+info.Name+".")
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					})
				}
				return layout.Dimensions{}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(11, fontMedium, pal.TextMuted, "VERSION")
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return p.dropdownFor(id).Layout(gtx, ui.dropdownStyle, info.Version, "none", info.Versions, info.Installed && !ui.busy["svc:version:"+id])
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return p.actions(gtx, ui, id, info, blocked)
					}),
				)
			}),
		)
	})
}

func (p *servicesUI) actions(gtx layout.Context, ui *UI, id string, info serviceInfo, blocked string) layout.Dimensions {
	busyStart := ui.busy["svc:start:"+id]
	busyStop := ui.busy["svc:stop:"+id]
	busyRestart := ui.busy["svc:restart:"+id]
	busyVersion := ui.busy["svc:version:"+id]
	transitional := isTransitional(info.Status)
	anyBusy := busyStart || busyStop || busyRestart || busyVersion

	if !info.Installed {
		return ui.button(gtx, clickFor(p.installBtns, id), "Install package", btnSecondary, true)
	}

	running := isRunning(info.Status)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if running {
				return ui.button(gtx, clickFor(p.stopBtns, id), "Stop", btnSecondary, !anyBusy && !transitional)
			}
			return ui.button(gtx, clickFor(p.startBtns, id), "Start", btnPrimary, !anyBusy && !transitional && blocked == "")
		}),
		layout.Rigid(hSpacer(8)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.button(gtx, clickFor(p.restartBtns, id), "Restart", btnGhost, running && !anyBusy && !transitional && blocked == "")
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !anyBusy {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10}.Layout(gtx, material.Loader(ui.theme).Layout)
		}),
	)
}

func serviceMeta(info serviceInfo) string {
	if !info.Installed {
		return "Package not installed · install it from Settings"
	}
	meta := fmt.Sprintf("Port %d", info.Port)
	if info.Version != "" {
		meta += " · current version " + info.Version
	}
	return meta
}

func (p *servicesUI) runtimeCard(gtx layout.Context, ui *UI, id string) layout.Dimensions {
	rt := ui.snap.runtime(id)
	pillK := pillNeutral
	status := "Not installed"
	if rt.Installed {
		if rt.Active != "" {
			pillK = pillSuccess
			status = "Active · " + rt.Active
		} else {
			pillK = pillInfo
			status = fmt.Sprintf("%d installed", len(rt.Versions))
		}
	}
	fg, bg := serviceAccent(id)

	meta := "Runtime not installed · install it from Settings"
	if rt.Installed {
		meta = fmt.Sprintf("Runtime · %d version(s) installed", len(rt.Versions))
	}

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.iconBadge(gtx, serviceIcon(ui, id), 42, fg, bg)
					}),
					layout.Rigid(hSpacer(14)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(16, fontSemiBold, pal.Text, rt.Name)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(vSpacer(3)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(12, fontNormal, pal.TextMuted, meta)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.pill(gtx, pillK, status)
					}),
					layout.Rigid(hSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.iconButton(gtx, clickFor(p.configBtns, "rt:"+id), ui.icons.settings, pal.TextMuted, rt.Installed)
					}),
				)
			}),
			layout.Rigid(vSpacer(14)),
			layout.Rigid(ui.divider),
			layout.Rigid(vSpacer(12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(11, fontMedium, pal.TextMuted, "VERSION")
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return p.dropdownFor("rt:"+id).Layout(gtx, ui.dropdownStyle, rt.Active, "none", rt.Versions, rt.Installed && !ui.busy["rt:use:"+id])
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !rt.Installed {
							return ui.button(gtx, clickFor(p.installBtns, "rt:"+id), "Install package", btnSecondary, true)
						}
						return layout.Dimensions{}
					}),
				)
			}),
		)
	})
}

func (p *servicesUI) phpMyAdminCard(gtx layout.Context, ui *UI) layout.Dimensions {
	installed := ui.snap.PhpMyAdminInstalled
	pillK := pillNeutral
	status := "Not installed"
	meta := "Tool not installed · install phpMyAdmin ZIP from Settings"
	if installed {
		pillK = pillInfo
		status = "Installed"
		meta = "Database web UI · http://phpmyadmin.test"
	}
	fg, bg := serviceAccent("phpmyadmin")

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.iconBadge(gtx, serviceIcon(ui, "phpmyadmin"), 42, fg, bg)
					}),
					layout.Rigid(hSpacer(14)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(16, fontSemiBold, pal.Text, "phpMyAdmin")
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(vSpacer(3)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(12, fontNormal, pal.TextMuted, meta)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.pill(gtx, pillK, status)
					}),
					layout.Rigid(hSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.iconButton(gtx, clickFor(p.configBtns, "phpmyadmin"), ui.icons.settings, pal.TextMuted, installed)
					}),
				)
			}),
			layout.Rigid(vSpacer(14)),
			layout.Rigid(ui.divider),
			layout.Rigid(vSpacer(12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(11, fontNormal, pal.TextMuted, "Requires Web Server + PHP + MariaDB/MySQL")
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !installed {
							return ui.button(gtx, &p.pmaInstall, "Install package", btnSecondary, true)
						}
						return ui.button(gtx, &p.pmaConfigure, "Configure", btnPrimary, !ui.busy["pma:configure"])
					}),
				)
			}),
		)
	})
}
