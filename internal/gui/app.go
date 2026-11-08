package gui

import (
	"fmt"
	"image"
	"log"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	backend "github.com/akilama471/WorkBench/internal/app"
	"github.com/sqweek/dialog"
)

type navEntry struct {
	id    pageID
	title string
	icon  *widget.Icon
}

type dialogResult struct {
	kind string
	path string
	err  error
}

// UI owns all widget state and renders immutable snapshots produced by the
// controller. It never calls into the backend itself.
type UI struct {
	backend *backend.Application
	theme   *material.Theme
	window  *app.Window
	icons   iconSet

	ctrl *controller
	snap *snapshot

	page      pageID
	nav       []navEntry
	navClicks []widget.Clickable
	busy      map[string]bool
	toast     *toastState
	dialogs   chan dialogResult

	dashboard dashboardUI
	services  servicesUI
	projects  projectsUI
	runtime   runtimeUI
	logs      logsUI
	settings  settingsUI
}

func NewUI(b *backend.Application) *UI {
	ui := &UI{
		backend: b,
		theme:   newMaterialTheme(),
		window:  new(app.Window),
		icons:   loadIcons(),
		snap:    emptySnapshot(),
		busy:    make(map[string]bool),
		dialogs: make(chan dialogResult, 4),
	}

	ui.nav = []navEntry{
		{pageDashboard, "Dashboard", ui.icons.dashboard},
		{pageServices, "Services", ui.icons.services},
		{pageProjects, "Projects", ui.icons.projects},
		{pageRuntime, "Runtime", ui.icons.runtime},
		{pageLogs, "Logs", ui.icons.logs},
		{pageSettings, "Settings", ui.icons.settings},
	}
	ui.navClicks = make([]widget.Clickable, len(ui.nav))

	ui.ctrl = newController(ui.window, b)
	ui.initPages()

	return ui
}

func (ui *UI) Run() {
	ui.window.Option(
		app.Title("WorkBench"),
		app.Size(unit.Dp(1280), unit.Dp(820)),
		app.MinSize(unit.Dp(1024), unit.Dp(700)),
	)

	ui.preload()
	ui.ctrl.start()

	go func() {
		if err := ui.loop(); err != nil {
			log.Printf("WorkBench GUI stopped: %v", err)
		}
	}()

	app.Main()
}

func (ui *UI) preload() {
	ui.request("refresh:status", func(c *controller) *outcome {
		c.refreshStatuses()
		return nil
	})
	ui.request("refresh:projects", func(c *controller) *outcome {
		if err := c.refreshProjects(); err != nil {
			return &outcome{err: err}
		}
		return nil
	})
}

func (ui *UI) loop() error {
	var ops op.Ops
	for {
		switch e := ui.window.Event().(type) {
		case app.DestroyEvent:
			ui.ctrl.stop()
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			ui.drain()
			ui.handleNav(gtx)
			ui.handleClicks(gtx)
			ui.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (ui *UI) drain() {
	for {
		select {
		case ev := <-ui.ctrl.events:
			ui.applyEvent(ev)
		case res := <-ui.dialogs:
			ui.handleDialog(res)
		default:
			return
		}
	}
}

func (ui *UI) applyEvent(ev ctrlEvent) {
	if ev.snapshot != nil {
		ui.applySnapshot(ev.snapshot)
	}
	if ev.key != "" {
		delete(ui.busy, ev.key)
	}
	if ev.result == nil {
		return
	}
	switch {
	case ev.result.err != nil:
		ui.showToast(toastError, ev.result.err.Error())
	case ev.result.success != "":
		ui.showToast(toastSuccess, ev.result.success)
	case ev.result.info != "":
		ui.showToast(toastInfo, ev.result.info)
	}
}

func (ui *UI) applySnapshot(s *snapshot) {
	ui.snap = s
	ui.settings.onSnapshot(s)
	ui.projects.prune(s)
}

func (ui *UI) showToast(kind toastKind, text string) {
	ui.toast = &toastState{kind: kind, text: text, at: time.Now()}
	ui.window.Invalidate()
	time.AfterFunc(5200*time.Millisecond, ui.window.Invalidate)
}

func (ui *UI) request(key string, run func(*controller) *outcome) {
	if key == "" {
		ui.ctrl.submit("", run)
		return
	}
	if ui.busy[key] {
		return
	}
	ui.busy[key] = true
	ui.ctrl.submit(key, run)
}

func (ui *UI) startDialog(kind string) {
	go func() {
		var path string
		var err error
		switch kind {
		case "add-project":
			path, err = dialog.Directory().Title("Add project folder").Browse()
		case "zip":
			path, err = dialog.File().Filter("ZIP archives", "zip").Title("Select package archive").Load()
		}
		select {
		case ui.dialogs <- dialogResult{kind: kind, path: path, err: err}:
			ui.window.Invalidate()
		case <-ui.ctrl.done:
		}
	}()
}

func (ui *UI) handleDialog(res dialogResult) {
	switch res.kind {
	case "add-project":
		ui.projects.picking = false
		if res.err != nil {
			ui.showToast(toastError, res.err.Error())
			return
		}
		if res.path == "" {
			return
		}
		path := res.path
		ui.request("projects:add", func(c *controller) *outcome {
			return c.addProject(path)
		})
	case "zip":
		ui.settings.browsing = false
		if res.err != nil {
			ui.showToast(toastError, res.err.Error())
			return
		}
		if res.path != "" {
			ui.settings.zipPath.SetText(res.path)
		}
	}
}

func (ui *UI) handleNav(gtx layout.Context) {
	for i := range ui.navClicks {
		if ui.navClicks[i].Clicked(gtx) {
			ui.goTo(ui.nav[i].id)
		}
	}
}

func (ui *UI) goTo(p pageID) {
	if ui.page == p {
		return
	}
	ui.page = p
	ui.onEnter(p)
}

func (ui *UI) onEnter(p pageID) {
	switch p {
	case pageDashboard:
		ui.request("refresh:status", func(c *controller) *outcome {
			c.refreshStatuses()
			return nil
		})
		ui.request("refresh:projects", func(c *controller) *outcome {
			if err := c.refreshProjects(); err != nil {
				return &outcome{err: err}
			}
			return nil
		})
	case pageServices:
		ui.request("refresh:status", func(c *controller) *outcome {
			c.refreshStatuses()
			return nil
		})
		ui.request("refresh:versions", func(c *controller) *outcome {
			c.refreshVersions()
			return nil
		})
	case pageProjects:
		ui.request("refresh:projects", func(c *controller) *outcome {
			if err := c.refreshProjects(); err != nil {
				return &outcome{err: err}
			}
			return nil
		})
	case pageRuntime:
		ui.request("refresh:versions", func(c *controller) *outcome {
			c.refreshVersions()
			return nil
		})
		ui.request("refresh:status", func(c *controller) *outcome {
			c.refreshStatuses()
			return nil
		})
	case pageLogs:
		ui.logs.reload(ui)
	case pageSettings:
		ui.settings.reload(ui)
	}
}

func (ui *UI) handleClicks(gtx layout.Context) {
	switch ui.page {
	case pageDashboard:
		ui.dashboard.clicks(gtx, ui)
	case pageServices:
		ui.services.clicks(gtx, ui)
	case pageProjects:
		ui.projects.clicks(gtx, ui)
	case pageRuntime:
		ui.runtime.clicks(gtx, ui)
	case pageLogs:
		ui.logs.clicks(gtx, ui)
	case pageSettings:
		ui.settings.clicks(gtx, ui)
	}
}

func (ui *UI) layout(gtx layout.Context) layout.Dimensions {
	return layout.Stack{Alignment: layout.NW}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					return ui.sidebar(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = gtx.Constraints.Max
							paint.Fill(gtx.Ops, pal.Canvas)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 26, Bottom: 22, Left: 30, Right: 30}.Layout(gtx, ui.pageContent)
						},
					)
				}),
			)
		}),
		layout.Stacked(ui.toastView),
	)
}

func (ui *UI) pageContent(gtx layout.Context) layout.Dimensions {
	switch ui.page {
	case pageDashboard:
		return ui.dashboard.layout(gtx, ui)
	case pageServices:
		return ui.services.layout(gtx, ui)
	case pageProjects:
		return ui.projects.layout(gtx, ui)
	case pageRuntime:
		return ui.runtime.layout(gtx, ui)
	case pageLogs:
		return ui.logs.layout(gtx, ui)
	case pageSettings:
		return ui.settings.layout(gtx, ui)
	default:
		return layout.Dimensions{}
	}
}

func (ui *UI) sidebar(gtx layout.Context) layout.Dimensions {
	width := gtx.Dp(232)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width

	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			paint.Fill(gtx.Ops, pal.Sidebar)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			return layout.Inset{Top: 22, Bottom: 20, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(ui.brand),
					layout.Rigid(vSpacer(28)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8, Bottom: 8}.Layout(gtx, ui.sectionLabel("WORKSPACE").Layout)
					}),
				}
				children = append(children, ui.navChildren(gtx)...)
				children = append(children,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.sidebarFooter(gtx)
					}),
				)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		},
	)
}

func (ui *UI) brand(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.iconBadge(gtx, ui.icons.computer, 38, white, pal.Primary)
		}),
		layout.Rigid(hSpacer(11)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.txt(15, fontBold, pal.SidebarText, "WorkBench")
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.txt(10, fontNormal, pal.SidebarMuted, "Local dev stack")
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		}),
	)
}

func (ui *UI) navChildren(gtx layout.Context) []layout.FlexChild {
	children := make([]layout.FlexChild, 0, len(ui.nav))
	for i := range ui.nav {
		i := i
		entry := ui.nav[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.navItem(gtx, &ui.navClicks[i], entry, ui.page == entry.id)
		}))
	}
	return children
}

func (ui *UI) navItem(gtx layout.Context, click *widget.Clickable, entry navEntry, selected bool) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					bg := transparent
					switch {
					case selected:
						bg = pal.SidebarActive
					case click.Hovered():
						bg = rgba(0x1E293B, 0xB0)
					}
					paintRounded(gtx, gtx.Dp(9), bg, transparent)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					fg := pal.SidebarMuted
					iconFg := pal.SidebarMuted
					if selected {
						fg = pal.SidebarText
						iconFg = rgb(0x93C5FD)
					}
					return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sz := gtx.Dp(18)
								gtx.Constraints.Min = image.Pt(sz, sz)
								gtx.Constraints.Max = gtx.Constraints.Min
								return entry.icon.Layout(gtx, iconFg)
							}),
							layout.Rigid(hSpacer(12)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := ui.txt(13, fontMedium, fg, entry.title)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					})
				},
			)
		})
	})
}

func (ui *UI) sidebarFooter(gtx layout.Context) layout.Dimensions {
	installed := ui.snap.installedCount()
	running := ui.snap.runningCount()
	php := ui.snap.PHP
	if php == "" {
		php = "not configured"
	}

	return ui.surface(gtx, rgba(0x1E293B, 0xB0), transparent, 10, layout.Inset{Top: 12, Bottom: 12, Left: 12, Right: 12}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(9, fontBold, pal.SidebarMuted, "ENVIRONMENT")
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(vSpacer(7)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(11, fontMedium, pal.SidebarText, fmt.Sprintf("%d of %d services running", running, installed))
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(vSpacer(3)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.mono(10, pal.SidebarMuted, "PHP "+php)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
		)
	})
}
