package gui

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const installKindPHP = "php"

type settingsUI struct {
	list widget.List

	kind       string
	kindClicks map[string]*widget.Clickable
	zipPath    widget.Editor
	browse     widget.Clickable
	install    widget.Clickable
	browsing   bool

	autoEnabled widget.Bool
	autoApache  widget.Bool
	autoMariaDB widget.Bool
	autoMySQL   widget.Bool
	autoDelay   widget.Editor
	applyAuto   widget.Clickable
	reloadAuto  widget.Clickable
	autoSynced  bool
}

func (p *settingsUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.kind = "apache"
	p.kindClicks = make(map[string]*widget.Clickable)
	p.zipPath.SingleLine = true
	p.autoDelay.SingleLine = true
	p.autoDelay.SetText("10")
	p.autoApache.Value = true
	p.autoMariaDB.Value = true
}

func (p *settingsUI) onSnapshot(s *snapshot) {
	if !s.AutoStart.Loaded || p.autoSynced {
		return
	}
	p.autoSynced = true
	p.autoEnabled.Value = s.AutoStart.Enabled
	p.autoApache.Value = containsFold(s.AutoStart.Services, "apache")
	p.autoMariaDB.Value = containsFold(s.AutoStart.Services, "mariadb")
	p.autoMySQL.Value = containsFold(s.AutoStart.Services, "mysql")
	if s.AutoStart.Enabled {
		p.autoDelay.SetText(strconv.Itoa(s.AutoStart.DelaySec))
	}
}

func (p *settingsUI) reload(ui *UI) {
	p.autoSynced = false
	ui.request("refresh:autostart", func(c *controller) *outcome {
		c.refreshAutoStart()
		return nil
	})
}

func (p *settingsUI) clicks(gtx layout.Context, ui *UI) {
	for _, kind := range installKinds() {
		kind := kind
		if clickFor(p.kindClicks, kind.id).Clicked(gtx) {
			p.kind = kind.id
		}
	}
	if p.browse.Clicked(gtx) {
		p.browsing = true
		ui.startDialog("zip")
	}
	if p.install.Clicked(gtx) {
		p.installPackage(ui)
	}

	if p.reloadAuto.Clicked(gtx) {
		p.reload(ui)
	}
	if p.applyAuto.Clicked(gtx) {
		p.applyAutoStart(ui)
	}
}

func (p *settingsUI) installPackage(ui *UI) {
	zipPath := strings.TrimSpace(p.zipPath.Text())
	if zipPath == "" {
		ui.showToast(toastError, "Choose a ZIP package before installing.")
		return
	}
	kind := p.kind
	ui.request("settings:install", func(c *controller) *outcome {
		return c.installPackage(kind, zipPath)
	})
}

func (p *settingsUI) applyAutoStart(ui *UI) {
	delay, err := strconv.Atoi(strings.TrimSpace(p.autoDelay.Text()))
	if err != nil || delay < 0 || delay > 600 {
		ui.showToast(toastError, "Start delay must be a whole number between 0 and 600 seconds.")
		return
	}

	var services []string
	if p.autoApache.Value {
		services = append(services, "apache")
	}
	if p.autoMariaDB.Value {
		services = append(services, "mariadb")
	}
	if p.autoMySQL.Value {
		services = append(services, "mysql")
	}
	if p.autoEnabled.Value && len(services) == 0 {
		ui.showToast(toastError, "Select at least one service to start automatically.")
		return
	}
	if !p.autoEnabled.Value && !ui.snap.AutoStart.Enabled {
		ui.showToast(toastInfo, "Windows auto-start is already disabled.")
		return
	}

	enabled := p.autoEnabled.Value
	ui.request("settings:autostart", func(c *controller) *outcome {
		return c.applyAutoStart(enabled, delay, services)
	})
}

func (p *settingsUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Settings", "Install packages and configure the Windows auto-start service.", nil)
		}),
		layout.Rigid(vSpacer(20)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(ui.theme, &p.list).Layout(gtx, 4, func(gtx layout.Context, index int) layout.Dimensions {
				var w layout.Widget
				switch index {
				case 0:
					w = func(gtx layout.Context) layout.Dimensions { return p.installCard(gtx, ui) }
				case 1:
					w = func(gtx layout.Context) layout.Dimensions { return p.autostartCard(gtx, ui) }
				case 2:
					w = func(gtx layout.Context) layout.Dimensions { return p.pathsCard(gtx, ui) }
				default:
					w = func(gtx layout.Context) layout.Dimensions { return p.aboutCard(gtx, ui) }
				}
				if index > 0 {
					return layout.Inset{Top: 16}.Layout(gtx, w)
				}
				return w(gtx)
			})
		}),
	)
}

type installKind struct {
	id    string
	label string
}

func installKinds() []installKind {
	return []installKind{
		{id: "apache", label: "Apache"},
		{id: installKindPHP, label: "PHP"},
		{id: "mariadb", label: "MariaDB"},
		{id: "mysql", label: "MySQL"},
	}
}

func (p *settingsUI) installCard(gtx layout.Context, ui *UI) layout.Dimensions {
	busy := ui.busy["settings:install"]

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.txt(17, fontSemiBold, pal.Text, "Install runtime package").Layout(gtx)
			}),
			layout.Rigid(vSpacer(4)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(12, fontNormal, pal.TextMuted, "Extract a WorkBench-ready ZIP archive into the runtime folder.")
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
			layout.Rigid(vSpacer(14)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, len(installKinds())*2)
				for i, kind := range installKinds() {
					kind := kind
					if i > 0 {
						children = append(children, layout.Rigid(hSpacer(8)))
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						current := p.kind == kind.id
						return ui.chip(gtx, clickFor(p.kindClicks, kind.id), kind.label, current)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			}),
			layout.Rigid(vSpacer(12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return ui.textField(gtx, &p.zipPath, `Path to package .zip`, ui.icons.storage)
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.browse, "Browse", btnSecondary, !p.browsing && !busy)
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.install, "Install", btnPrimary, !busy)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !busy {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(material.Loader(ui.theme).Layout),
						layout.Rigid(hSpacer(10)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := ui.txt(12, fontNormal, pal.TextMuted, "Extracting and validating the package…")
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
					)
				})
			}),
		)
	})
}

func (p *settingsUI) autostartCard(gtx layout.Context, ui *UI) layout.Dimensions {
	auto := ui.snap.AutoStart
	busy := ui.busy["settings:autostart"]
	status := "Disabled"
	statusKind := pillNeutral
	if auto.Enabled {
		status = "Enabled"
		statusKind = pillSuccess
	}

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.txt(17, fontSemiBold, pal.Text, "Windows auto-start").Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.pill(gtx, statusKind, status)
					}),
				)
			}),
			layout.Rigid(vSpacer(4)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(12, fontNormal, pal.TextMuted, "Registers WorkBench as a Windows service. Applying changes asks for administrator approval.")
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
			layout.Rigid(vSpacer(14)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.toggle(gtx, &p.autoEnabled, "Enable the WorkBench auto-start service")
			}),
			layout.Rigid(vSpacer(14)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !p.autoEnabled.Value {
					gtx = gtx.Disabled()
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(11, fontMedium, pal.TextMuted, "SERVICES TO START")
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(vSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return ui.toggle(gtx, &p.autoApache, "Apache")
							}),
							layout.Rigid(hSpacer(18)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return ui.toggle(gtx, &p.autoMariaDB, "MariaDB")
							}),
							layout.Rigid(hSpacer(18)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return ui.toggle(gtx, &p.autoMySQL, "MySQL")
							}),
						)
					}),
					layout.Rigid(vSpacer(14)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(12, fontMedium, pal.Text, "Start delay")
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(hSpacer(10)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(80)
								gtx.Constraints.Max.X = gtx.Constraints.Min.X
								return ui.textField(gtx, &p.autoDelay, "10", nil)
							}),
							layout.Rigid(hSpacer(8)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(12, fontNormal, pal.TextMuted, "seconds")
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if auto.Err == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := ui.txt(11, fontMedium, pal.Danger, "Could not read the current service configuration: "+auto.Err)
					l.MaxLines = 2
					return l.Layout(gtx)
				})
			}),
			layout.Rigid(vSpacer(16)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.applyAuto, "Apply changes", btnPrimary, !busy)
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.reloadAuto, "Reload config", btnSecondary, !busy)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !busy && !ui.busy["refresh:autostart"] {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 12}.Layout(gtx, material.Loader(ui.theme).Layout)
					}),
				)
			}),
		)
	})
}

func (p *settingsUI) pathsCard(gtx layout.Context, ui *UI) layout.Dimensions {
	order := []string{"Root", "Binaries", "Projects (www)", "Config", "Logs", "Database"}

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(order)*2+2)
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.txt(17, fontSemiBold, pal.Text, "Environment paths").Layout(gtx)
			}),
			layout.Rigid(vSpacer(10)),
		)
		for i, key := range order {
			key := key
			if i > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, ui.divider)
				}))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				value := ui.snap.Paths[key]
				if value == "" {
					value = "not available"
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(120)
						gtx.Constraints.Max.X = gtx.Constraints.Min.X
						l := ui.txt(12, fontMedium, pal.TextMuted, key)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := ui.mono(11, pal.Text, value)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (p *settingsUI) aboutCard(gtx layout.Context, ui *UI) layout.Dimensions {
	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.iconBadge(gtx, ui.icons.info, 36, pal.Primary, pal.PrimarySoft)
			}),
			layout.Rigid(hSpacer(12)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.txt(13, fontSemiBold, pal.Text, "WorkBench desktop").Layout(gtx)
					}),
					layout.Rigid(vSpacer(2)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(11, fontNormal, pal.TextMuted, fmt.Sprintf("Native Gio interface. Logs and status are read from %s.", ui.snap.Paths["Root"]))
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				)
			}),
		)
	})
}
