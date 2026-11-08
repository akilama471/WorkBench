package gui

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type projectsUI struct {
	list   widget.List
	search widget.Editor

	scan widget.Clickable
	add  widget.Clickable

	removeBtns  map[string]*widget.Clickable
	confirmBtns map[string]*widget.Clickable
	cancelBtns  map[string]*widget.Clickable

	pending string
	picking bool
}

func (p *projectsUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.search.SingleLine = true
	p.removeBtns = make(map[string]*widget.Clickable)
	p.confirmBtns = make(map[string]*widget.Clickable)
	p.cancelBtns = make(map[string]*widget.Clickable)
}

func (p *projectsUI) prune(s *snapshot) {
	if p.pending == "" {
		return
	}
	for _, pr := range s.projectList() {
		if pr.Path == p.pending {
			return
		}
	}
	p.pending = ""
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

	for _, pr := range ui.snap.projectList() {
		pr := pr
		if clickFor(p.removeBtns, pr.Path).Clicked(gtx) {
			p.pending = pr.Path
		}
		if clickFor(p.confirmBtns, pr.Path).Clicked(gtx) {
			path := pr.Path
			p.pending = ""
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
		if strings.Contains(strings.ToLower(pr.Name), q) || strings.Contains(strings.ToLower(pr.Path), q) {
			out = append(out, pr)
		}
	}
	return out
}

func (p *projectsUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	projects := p.filtered(ui.snap)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Projects", "Web roots served by Apache. Removing a project never deletes files.", func(gtx layout.Context) layout.Dimensions {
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
					return ui.textField(gtx, &p.search, "Search by name or path", ui.icons.search)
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
	busy := ui.busy["projects:remove:"+pr.Path]

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.iconBadge(gtx, ui.icons.folder, 36, pal.Primary, pal.PrimarySoft)
		}),
		layout.Rigid(hSpacer(12)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.txt(14, fontSemiBold, pal.Text, pr.Name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(vSpacer(2)),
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
		layout.Rigid(hSpacer(14)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !confirming {
				return ui.smallButton(gtx, clickFor(p.removeBtns, pr.Path), "Untrack", btnDangerGhost, !busy)
			}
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
		}),
	)
}
