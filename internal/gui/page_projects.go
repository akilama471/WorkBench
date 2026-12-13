package gui

import (
	"fmt"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	backend "github.com/akilama471/WorkBench/internal/app"
	"github.com/akilama471/WorkBench/internal/gui/widgets"
)

type projectsUI struct {
	list   widget.List
	search widget.Editor

	scan widget.Clickable
	add  widget.Clickable

	folderBtns   map[string]*widget.Clickable
	editorBtns   map[string]*widget.Clickable
	settingsBtns map[string]*widget.Clickable
	domainBtns   map[string]*widget.Clickable
	removeBtns   map[string]*widget.Clickable
	confirmBtns  map[string]*widget.Clickable
	cancelBtns   map[string]*widget.Clickable

	pending string
	picking bool

	// Inline settings editor state
	editingPath   string
	cfgEnabled    widget.Bool
	cfgSSL        widget.Bool
	cfgDomain     widget.Editor
	cfgRunningDir string
	cfgAliases    widget.Editor
	cfgExtra      widget.Editor
	cfgServer     string
	cfgPHP        string
	serverDD      widgets.Dropdown
	phpDD         widgets.Dropdown
	runningDirDD  widgets.Dropdown
	editHTBtn     widget.Clickable
	editVhostBtn  widget.Clickable
	saveCfgBtn    widget.Clickable
	cancelCfgBtn  widget.Clickable
}

const runningDirRootLabel = "(Project Root)"

func (p *projectsUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.search.SingleLine = true
	p.cfgDomain.SingleLine = true
	p.cfgAliases.SingleLine = true
	p.cfgExtra.SingleLine = false

	p.folderBtns = make(map[string]*widget.Clickable)
	p.editorBtns = make(map[string]*widget.Clickable)
	p.settingsBtns = make(map[string]*widget.Clickable)
	p.domainBtns = make(map[string]*widget.Clickable)
	p.removeBtns = make(map[string]*widget.Clickable)
	p.confirmBtns = make(map[string]*widget.Clickable)
	p.cancelBtns = make(map[string]*widget.Clickable)
}

func (p *projectsUI) loadEditor(pr projectInfo) {
	p.editingPath = pr.Path
	p.cfgEnabled.Value = pr.DomainEnabled
	p.cfgSSL.Value = pr.SSL
	p.cfgDomain.SetText(pr.Domain)
	p.cfgRunningDir = runningDirRootLabel
	if pr.DocumentRoot != "" {
		if rel, err := filepath.Rel(pr.Path, pr.DocumentRoot); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			p.cfgRunningDir = filepath.ToSlash(rel)
		}
	}
	p.cfgAliases.SetText(strings.Join(pr.Aliases, ", "))
	p.cfgExtra.SetText(pr.ExtraDirectives)
	p.cfgServer = pr.WebServer
	if p.cfgServer == "" {
		p.cfgServer = "apache"
	}
	p.cfgPHP = pr.PHPVersion
	if p.cfgPHP == "" {
		p.cfgPHP = "Active (Default)"
	}
}

func (p *projectsUI) prune(s *snapshot) {
	if p.pending != "" {
		found := false
		for _, pr := range s.projectList() {
			if pr.Path == p.pending {
				found = true
				break
			}
		}
		if !found {
			p.pending = ""
		}
	}
	if p.editingPath != "" {
		found := false
		for _, pr := range s.projectList() {
			if pr.Path == p.editingPath {
				found = true
				break
			}
		}
		if !found {
			p.editingPath = ""
		}
	}
}

func (p *projectsUI) serverOptions(s *snapshot) []string {
	var opts []string
	if s.service("apache").Installed {
		opts = append(opts, "apache")
	}
	if s.service("nginx").Installed {
		opts = append(opts, "nginx")
	}
	if len(opts) == 0 {
		return []string{"apache", "nginx"}
	}
	return opts
}

func (p *projectsUI) phpOptions(s *snapshot) []string {
	opts := []string{"Active (Default)"}
	opts = append(opts, s.PHPVersions...)
	return opts
}

func (p *projectsUI) runningDirOptions(pr projectInfo) []string {
	opts := []string{runningDirRootLabel}
	opts = append(opts, pr.RunningDirs...)
	if p.cfgRunningDir != "" && p.cfgRunningDir != runningDirRootLabel {
		found := false
		for _, o := range opts {
			if o == p.cfgRunningDir {
				found = true
				break
			}
		}
		if !found {
			opts = append(opts, p.cfgRunningDir)
		}
	}
	return opts
}

func (p *projectsUI) editingProject(s *snapshot) (projectInfo, bool) {
	for _, pr := range s.projectList() {
		if pr.Path == p.editingPath {
			return pr, true
		}
	}
	return projectInfo{}, false
}

func (p *projectsUI) clicks(gtx layout.Context, ui *UI) {
	if p.scan.Clicked(gtx) {
		ui.request("projects:scan", func(c *controller) *outcome {
			return c.scanProjects()
		})
	}
	if p.add.Clicked(gtx) {
		p.picking = true
		ui.startDialog("add-project")
	}

	if p.editingPath != "" {
		if chosen, ok := p.serverDD.Update(gtx, p.serverOptions(ui.snap)); ok {
			p.cfgServer = chosen
		}
		if chosen, ok := p.phpDD.Update(gtx, p.phpOptions(ui.snap)); ok {
			p.cfgPHP = chosen
		}
		if pr, ok := p.editingProject(ui.snap); ok {
			if chosen, ok := p.runningDirDD.Update(gtx, p.runningDirOptions(pr)); ok {
				p.cfgRunningDir = chosen
			}
		}
		if p.editHTBtn.Clicked(gtx) {
			path := p.editingPath
			ui.request("projects:edit-ht:"+path, func(c *controller) *outcome {
				return c.openProjectConfig(path, "htaccess")
			})
		}
		if p.editVhostBtn.Clicked(gtx) {
			path := p.editingPath
			ui.request("projects:edit-vhost:"+path, func(c *controller) *outcome {
				return c.openProjectConfig(path, "vhost")
			})
		}
		if p.cancelCfgBtn.Clicked(gtx) {
			p.editingPath = ""
		}
		if p.saveCfgBtn.Clicked(gtx) {
			path := p.editingPath
			phpVer := p.cfgPHP
			if phpVer == "Active (Default)" {
				phpVer = ""
			}
			var aliases []string
			for _, a := range strings.Split(p.cfgAliases.Text(), ",") {
				a = strings.TrimSpace(a)
				if a != "" {
					aliases = append(aliases, a)
				}
			}
			docRoot := path
			if p.cfgRunningDir != "" && p.cfgRunningDir != runningDirRootLabel {
				docRoot = filepath.Join(path, filepath.FromSlash(p.cfgRunningDir))
			}
			cfg := backend.ProjectSiteSettings{
				Enabled:         p.cfgEnabled.Value,
				Domain:          strings.TrimSpace(p.cfgDomain.Text()),
				DocumentRoot:    docRoot,
				WebServer:       p.cfgServer,
				PHPVersion:      phpVer,
				SSL:             p.cfgSSL.Value,
				Aliases:         aliases,
				ExtraDirectives: p.cfgExtra.Text(),
			}
			p.editingPath = ""
			ui.request("projects:save:"+path, func(c *controller) *outcome {
				return c.saveProjectSettings(path, cfg)
			})
		}
	}

	for _, pr := range ui.snap.projectList() {
		pr := pr
		if clickFor(p.folderBtns, pr.Path).Clicked(gtx) {
			path := pr.Path
			ui.request("projects:folder:"+path, func(c *controller) *outcome {
				return c.openProjectFolder(path)
			})
		}
		if clickFor(p.editorBtns, pr.Path).Clicked(gtx) {
			path := pr.Path
			ui.request("projects:editor:"+path, func(c *controller) *outcome {
				return c.openProjectEditor(path)
			})
		}
		if clickFor(p.domainBtns, pr.Path).Clicked(gtx) {
			path := pr.Path
			ui.request("projects:browse:"+path, func(c *controller) *outcome {
				return c.openProjectURL(path)
			})
		}
		if clickFor(p.settingsBtns, pr.Path).Clicked(gtx) {
			if p.editingPath == pr.Path {
				p.editingPath = ""
			} else {
				p.loadEditor(pr)
			}
		}
		if clickFor(p.removeBtns, pr.Path).Clicked(gtx) {
			p.pending = pr.Path
		}
		if clickFor(p.confirmBtns, pr.Path).Clicked(gtx) {
			path := pr.Path
			p.pending = ""
			if p.editingPath == path {
				p.editingPath = ""
			}
			ui.request("projects:remove:"+path, func(c *controller) *outcome {
				return c.removeProject(path)
			})
		}
		if clickFor(p.cancelBtns, pr.Path).Clicked(gtx) {
			p.pending = ""
		}
	}
}

func (p *projectsUI) query() string {
	return strings.TrimSpace(strings.ToLower(p.search.Text()))
}

func (p *projectsUI) filtered(s *snapshot) []projectInfo {
	q := p.query()
	if q == "" {
		return s.projectList()
	}
	out := make([]projectInfo, 0, len(s.projectList()))
	for _, pr := range s.projectList() {
		if strings.Contains(strings.ToLower(pr.Name), q) ||
			strings.Contains(strings.ToLower(pr.Path), q) ||
			strings.Contains(strings.ToLower(pr.Domain), q) {
			out = append(out, pr)
		}
	}
	return out
}

func (p *projectsUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	projects := p.filtered(ui.snap)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Projects", "Local web projects with automatic *.test domains, vhost settings, and quick actions.", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.scan, "Scan www", btnSecondary, !ui.busy["projects:scan"])
					}),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.add, "Add folder", btnPrimary, !p.picking)
					}),
				)
			})
		}),
		layout.Rigid(vSpacer(18)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return ui.textField(gtx, &p.search, "Search by name, domain, or path", ui.icons.search)
				}),
				layout.Rigid(hSpacer(12)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.pill(gtx, pillNeutral, fmt.Sprintf("%d tracked", len(ui.snap.projectList())))
				}),
			)
		}),
		layout.Rigid(vSpacer(14)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if !ui.snap.ProjectsLoaded {
				return ui.loadingView(gtx, "Loading tracked projects…")
			}
			if len(ui.snap.projectList()) == 0 {
				return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
					return ui.emptyState(gtx, ui.icons.folder, "No projects tracked yet", "Scan your www folder to pick up existing projects, or add any folder on disk.", func(gtx layout.Context) layout.Dimensions {
						return ui.button(gtx, &p.add, "Add project folder", btnPrimary, true)
					})
				})
			}
			if len(projects) == 0 {
				return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
					return ui.emptyState(gtx, ui.icons.search, "No matching projects", "Nothing matches \""+p.search.Text()+"\". Clear the search to see all tracked projects.", nil)
				})
			}

			return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
				return material.List(ui.theme, &p.list).Layout(gtx, len(projects), func(gtx layout.Context, index int) layout.Dimensions {
					row := func(gtx layout.Context) layout.Dimensions {
						return p.projectRow(gtx, ui, projects[index])
					}
					if index > 0 {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, ui.divider)
							}),
							layout.Rigid(row),
						)
					}
					return row(gtx)
				})
			})
		}),
	)
}

func (p *projectsUI) projectRow(gtx layout.Context, ui *UI, pr projectInfo) layout.Dimensions {
	confirming := p.pending == pr.Path
	editing := p.editingPath == pr.Path
	busy := ui.busy["projects:remove:"+pr.Path] || ui.busy["projects:save:"+pr.Path]

	headerRow := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.iconBadge(gtx, ui.icons.folder, 36, pal.Primary, pal.PrimarySoft)
		}),
		layout.Rigid(hSpacer(12)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := ui.txt(14, fontSemiBold, pal.Text, pr.Name)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(hSpacer(8)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return ui.pill(gtx, pillInfo, projectTypeLabel(pr.Type))
						}),
						layout.Rigid(hSpacer(6)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !pr.DomainEnabled {
								return layout.Dimensions{}
							}
							srv := pr.WebServer
							if srv == "" {
								srv = "apache"
							}
							return ui.pill(gtx, pillNeutral, srv)
						}),
						layout.Rigid(hSpacer(6)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !pr.DomainEnabled || pr.PHPVersion == "" {
								return layout.Dimensions{}
							}
							return ui.pill(gtx, pillNeutral, "PHP "+pr.PHPVersion)
						}),
						layout.Rigid(hSpacer(6)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !pr.DomainEnabled || !pr.SSL {
								return layout.Dimensions{}
							}
							return ui.pill(gtx, pillSuccess, "HTTPS")
						}),
					)
				}),
				layout.Rigid(vSpacer(2)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.mono(10, pal.TextMuted, pr.Path)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !pr.DomainEnabled || pr.Domain == "" {
						return layout.Dimensions{}
					}
					scheme := "http"
					if pr.SSL {
						scheme = "https"
					}
					urlStr := scheme + "://" + pr.Domain
					return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return clickFor(p.domainBtns, pr.Path).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := ui.txt(11, fontMedium, pal.Primary, urlStr)
							l.MaxLines = 1
							return l.Layout(gtx)
						})
					})
				}),
			)
		}),
		layout.Rigid(hSpacer(10)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if confirming {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := ui.txt(11, fontMedium, pal.Danger, "Remove link?")
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(hSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.smallButton(gtx, clickFor(p.confirmBtns, pr.Path), "Confirm", btnDanger, !busy)
					}),
					layout.Rigid(hSpacer(4)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.smallButton(gtx, clickFor(p.cancelBtns, pr.Path), "Cancel", btnGhost, !busy)
					}),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.smallButton(gtx, clickFor(p.folderBtns, pr.Path), "Folder", btnSecondary, !busy)
				}),
				layout.Rigid(hSpacer(6)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.smallButton(gtx, clickFor(p.editorBtns, pr.Path), "Editor", btnSecondary, !busy)
				}),
				layout.Rigid(hSpacer(6)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := "Settings"
					kind := btnSecondary
					if editing {
						label = "Close"
						kind = btnGhost
					}
					return ui.smallButton(gtx, clickFor(p.settingsBtns, pr.Path), label, kind, !busy)
				}),
				layout.Rigid(hSpacer(6)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.smallButton(gtx, clickFor(p.removeBtns, pr.Path), "Untrack", btnDangerGhost, !busy)
				}),
			)
		}),
	)

	if !editing {
		return headerRow
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return headerRow }),
		layout.Rigid(vSpacer(10)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return p.settingsPanel(gtx, ui, pr, busy)
		}),
	)
}

func (p *projectsUI) settingsPanel(gtx layout.Context, ui *UI, pr projectInfo, busy bool) layout.Dimensions {
	return layout.Inset{Left: 48, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.toggle(gtx, &p.cfgEnabled, "Enable *.test domain")
					}),
					layout.Rigid(hSpacer(20)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.toggle(gtx, &p.cfgSSL, "Enable HTTPS (SSL)")
					}),
				)
			}),
			layout.Rigid(vSpacer(10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return p.labeledField(gtx, ui, "Domain", &p.cfgDomain, "myapp.test")
					}),
					layout.Rigid(hSpacer(12)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return ui.txt(11, fontMedium, pal.TextMuted, "Web Server").Layout(gtx)
							}),
							layout.Rigid(vSpacer(4)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return p.serverDD.Layout(gtx, ui.dropdownStyle, p.cfgServer, "apache", p.serverOptions(ui.snap), p.cfgEnabled.Value && !busy)
							}),
						)
					}),
					layout.Rigid(hSpacer(12)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return ui.txt(11, fontMedium, pal.TextMuted, "PHP Version").Layout(gtx)
							}),
							layout.Rigid(vSpacer(4)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return p.phpDD.Layout(gtx, ui.dropdownStyle, p.cfgPHP, "Active (Default)", p.phpOptions(ui.snap), p.cfgEnabled.Value && !busy)
							}),
						)
					}),
				)
			}),
			layout.Rigid(vSpacer(10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return ui.txt(11, fontMedium, pal.TextMuted, "Running Directory").Layout(gtx)
							}),
							layout.Rigid(vSpacer(4)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return p.runningDirDD.Layout(gtx, ui.dropdownStyle, p.cfgRunningDir, runningDirRootLabel, p.runningDirOptions(pr), p.cfgEnabled.Value && !busy)
							}),
						)
					}),
					layout.Rigid(hSpacer(12)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return p.labeledField(gtx, ui, "Aliases (comma-separated)", &p.cfgAliases, "www.myapp.test")
					}),
				)
			}),
			layout.Rigid(vSpacer(10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				hint := "Extra Apache <VirtualHost> directives (e.g. Header set ...)"
				if p.cfgServer == "nginx" {
					hint = "Extra Nginx server { } directives (e.g. client_max_body_size 32M;)"
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.txt(11, fontMedium, pal.TextMuted, hint).Layout(gtx)
					}),
					layout.Rigid(vSpacer(4)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(64)
						return ui.textField(gtx, &p.cfgExtra, "Optional server directives...", nil)
					}),
				)
			}),
			layout.Rigid(vSpacer(12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.smallButton(gtx, &p.editHTBtn, "Edit .htaccess", btnSecondary, !busy)
					}),
					layout.Rigid(hSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						label := "Edit Apache Vhost"
						if p.cfgServer == "nginx" {
							label = "Edit Nginx server {}"
						}
						return ui.smallButton(gtx, &p.editVhostBtn, label, btnSecondary, pr.DomainEnabled && !busy)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.smallButton(gtx, &p.cancelCfgBtn, "Cancel", btnGhost, !busy)
					}),
					layout.Rigid(hSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.smallButton(gtx, &p.saveCfgBtn, "Save & Apply", btnPrimary, !busy)
					}),
				)
			}),
		)
	})
}

func (p *projectsUI) labeledField(gtx layout.Context, ui *UI, label string, ed *widget.Editor, hint string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.txt(11, fontMedium, pal.TextMuted, label).Layout(gtx)
		}),
		layout.Rigid(vSpacer(4)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.textField(gtx, ed, hint, nil)
		}),
	)
}
