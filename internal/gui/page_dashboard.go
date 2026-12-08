package gui

import (
	"fmt"
	"image/color"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type dashboardUI struct {
	list widget.List

	refresh  widget.Clickable
	startAll widget.Clickable
	manage   widget.Clickable

	startBtns   map[string]*widget.Clickable
	stopBtns    map[string]*widget.Clickable
	restartBtns map[string]*widget.Clickable
	installBtns map[string]*widget.Clickable
}

func (p *dashboardUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.startBtns = make(map[string]*widget.Clickable)
	p.stopBtns = make(map[string]*widget.Clickable)
	p.restartBtns = make(map[string]*widget.Clickable)
	p.installBtns = make(map[string]*widget.Clickable)
}

func (p *dashboardUI) clicks(gtx layout.Context, ui *UI) {
	if p.refresh.Clicked(gtx) {
		ui.request("refresh:dashboard", func(c *controller) *outcome {
			c.refreshStatuses()
			if err := c.refreshProjects(); err != nil {
				return &outcome{err: err}
			}
			return nil
		})
	}
	if p.startAll.Clicked(gtx) {
		ui.request("svc:startall", func(c *controller) *outcome {
			return c.startAll()
		})
	}
	if p.manage.Clicked(gtx) {
		ui.goTo(pageProjects)
	}

	for _, id := range serviceOrder {
		id := id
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
	}
}

func (p *dashboardUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Dashboard", "Control your local development stack at a glance.", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.refresh, "Refresh", btnSecondary, !ui.busy["refresh:dashboard"])
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.startAll, "Start all", btnPrimary, ui.snap.StatusLoaded && !ui.busy["svc:startall"])
					}),
				)
			})
		}),
		layout.Rigid(vSpacer(20)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if !ui.snap.StatusLoaded {
				return ui.loadingView(gtx, "Reading environment status…")
			}
			return material.List(ui.theme, &p.list).Layout(gtx, 2, func(gtx layout.Context, index int) layout.Dimensions {
				switch index {
				case 0:
					return p.serviceCards(gtx, ui)
				default:
					return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return p.projectsCard(gtx, ui)
					})
				}
			})
		}),
	)
}

func (p *dashboardUI) serviceCards(gtx layout.Context, ui *UI) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(serviceOrder)*2)
	for i, id := range serviceOrder {
		if i > 0 {
			children = append(children, layout.Rigid(hSpacer(16)))
		}
		id := id
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			// Pin both min and max height: inside a scrolling list the max is
			// unbounded, which would make the card's Flexed spacer expand to
			// Gio's infinity constant.
			h := gtx.Dp(212)
			gtx.Constraints.Min.Y = h
			gtx.Constraints.Max.Y = h
			return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
				return p.serviceCard(gtx, ui, id)
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
}

func (p *dashboardUI) serviceCard(gtx layout.Context, ui *UI, id string) layout.Dimensions {
	info := ui.snap.service(id)
	status := info.Status
	if !info.Installed {
		status = "Not installed"
	}

	meta := "Not installed"
	if info.Installed {
		meta = fmt.Sprintf("Port %d", info.Port)
		if info.Version != "" {
			meta += " · v" + info.Version
		}
	}

	blocked := blockedBy(ui, id)
	fg, bg := serviceAccent(id)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.iconBadge(gtx, serviceIcon(ui, id), 38, fg, bg)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.pill(gtx, statusPillKind(status), status)
				}),
			)
		}),
		layout.Rigid(vSpacer(16)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := ui.txt(16, fontSemiBold, pal.Text, info.Name)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(vSpacer(4)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := ui.txt(12, fontNormal, pal.TextMuted, meta)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if blocked == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(11, fontMedium, pal.Warning, "Port 3306 is held by "+blocked)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Rigid(vSpacer(14)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return p.serviceButtons(gtx, ui, id, info, blocked)
		}),
	)
}

func (p *dashboardUI) serviceButtons(gtx layout.Context, ui *UI, id string, info serviceInfo, blocked string) layout.Dimensions {
	busyStart := ui.busy["svc:start:"+id]
	busyStop := ui.busy["svc:stop:"+id]
	busyRestart := ui.busy["svc:restart:"+id]
	transitional := isTransitional(info.Status)
	anyBusy := busyStart || busyStop || busyRestart

	if !info.Installed {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.button(gtx, clickFor(p.installBtns, id), "Install", btnSecondary, true)
			}),
		)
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
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(hSpacer(8)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return material.Loader(ui.theme).Layout(gtx)
				}),
			)
		}),
	)
}

func (p *dashboardUI) projectsCard(gtx layout.Context, ui *UI) layout.Dimensions {
	projects := ui.snap.projectList()

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.txt(17, fontSemiBold, pal.Text, "Projects").Layout(gtx)
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.pill(gtx, pillInfo, fmt.Sprintf("%d", len(projects)))
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.smallButton(gtx, &p.manage, "Manage projects", btnGhost, true)
					}),
				)
			}),
			layout.Rigid(vSpacer(12)),
			layout.Rigid(ui.divider),
			layout.Rigid(vSpacer(10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !ui.snap.ProjectsLoaded {
					return ui.loadingView(gtx, "Loading projects…")
				}
				if len(projects) == 0 {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return ui.iconBadge(gtx, ui.icons.folder, 34, pal.TextMuted, pal.SurfaceMuted)
						}),
						layout.Rigid(hSpacer(12)),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := ui.txt(13, fontMedium, pal.Text, "No projects tracked yet")
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := ui.txt(11, fontNormal, pal.TextMuted, "Scan the www folder or add a project directory.")
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
							)
						}),
					)
				}

				children := make([]layout.FlexChild, 0, 6)
				limit := len(projects)
				if limit > 5 {
					limit = 5
				}
				for i := 0; i < limit; i++ {
					pr := projects[i]
					if i > 0 {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, ui.divider)
						}))
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return p.projectRow(gtx, ui, pr)
					}))
				}
				if len(projects) > limit {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := ui.txt(11, fontMedium, pal.TextMuted, fmt.Sprintf("+%d more projects", len(projects)-limit))
							l.MaxLines = 1
							return l.Layout(gtx)
						})
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
		)
	})
}

func (p *dashboardUI) projectRow(gtx layout.Context, ui *UI, pr projectInfo) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.iconBadge(gtx, ui.icons.folder, 30, pal.Primary, pal.PrimarySoft)
		}),
		layout.Rigid(hSpacer(10)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.txt(13, fontMedium, pal.Text, pr.Name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.mono(10, pal.TextMuted, pr.Path)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		}),
		layout.Rigid(hSpacer(12)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pill(gtx, pillInfo, projectTypeLabel(pr.Type))
		}),
	)
}

func clickFor(m map[string]*widget.Clickable, id string) *widget.Clickable {
	c, ok := m[id]
	if !ok {
		c = new(widget.Clickable)
		m[id] = c
	}
	return c
}

func blockedBy(ui *UI, id string) string {
	switch id {
	case "mariadb":
		if isRunning(ui.snap.service("mysql").Status) {
			return "MySQL"
		}
	case "mysql":
		if isRunning(ui.snap.service("mariadb").Status) {
			return "MariaDB"
		}
	}
	return ""
}

func serviceAccent(id string) (fg, bg color.NRGBA) {
	switch id {
	case "nginx":
		return rgb(hexSuccess), softOf(hexSuccess)
	case "mariadb", "php":
		return rgb(hexViolet), softOf(hexViolet)
	case "mysql", "python":
		return rgb(hexCyan), softOf(hexCyan)
	case "mailpit", "phpmyadmin":
		return rgb(hexWarning), softOf(hexWarning)
	case "node":
		return rgb(hexSuccess), softOf(hexSuccess)
	default:
		return pal.Primary, pal.PrimarySoft
	}
}

func serviceIcon(ui *UI, id string) *widget.Icon {
	switch id {
	case "mariadb", "mysql", "phpmyadmin":
		return ui.icons.storage
	case "php", "node", "python":
		return ui.icons.code
	default:
		return ui.icons.computer
	}
}

func projectTypeLabel(t string) string {
	if t == "" {
		return "generic"
	}
	return t
}
