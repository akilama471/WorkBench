package gui

import (
	"fmt"
	"image"
	"log"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	backend "github.com/akilama471/WorkBench/internal/app"
	"github.com/akilama471/WorkBench/internal/gui/widgets"
	"github.com/sqweek/dialog"
)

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

	dropdownStyle widgets.DropdownStyle
	buttonStyle   widgets.ButtonStyle
	sidebarStyle  widgets.SidebarStyle

	ctrl *controller
	snap *snapshot

	page         pageID
	sidebar      widgets.Sidebar
	sidebarItems []widgets.SidebarItem
	busy         map[string]bool
	toast        *toastState
	dialogs      chan dialogResult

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

	ui.dropdownStyle = newDropdownStyle(ui.theme, ui.icons)
	ui.buttonStyle = newButtonStyle(ui.theme)
	ui.sidebarStyle = newSidebarStyle(ui.theme, ui.icons)

	ui.sidebarItems = []widgets.SidebarItem{
		{ID: int(pageDashboard), Title: "Dashboard", Icon: ui.icons.dashboard},
		{ID: int(pageServices), Title: "Services", Icon: ui.icons.services},
		{ID: int(pageProjects), Title: "Projects", Icon: ui.icons.projects},
		{ID: int(pageRuntime), Title: "Runtime", Icon: ui.icons.runtime},
		{ID: int(pageLogs), Title: "Logs", Icon: ui.icons.logs},
		{ID: int(pageSettings), Title: "Settings", Icon: ui.icons.settings},
	}

	ui.ctrl = newController(ui.window, b)
	ui.initPages()

	return ui
}

func (ui *UI) Run() {
	ui.window.Option(
		app.Title("WorkBench"),
		app.Size(unit.Dp(1280), unit.Dp(820)),
		app.MinSize(unit.Dp(1280), unit.Dp(820)),
		app.MaxSize(unit.Dp(1280), unit.Dp(820)),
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
		case app.ViewEvent:
			lockWindowFrame(e)
		case app.DestroyEvent:
			ui.ctrl.stop()
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			ui.drain()
			if id, ok := ui.sidebar.Update(gtx, ui.sidebarItems); ok {
				ui.goTo(pageID(id))
			}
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
					return ui.sidebar.Layout(gtx, ui.sidebarStyle, ui.sidebarItems, int(ui.page), ui.sidebarFooter())
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = gtx.Constraints.Max
							fillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Min}, pal.Canvas)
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

func (ui *UI) sidebarFooter() widgets.SidebarFooter {
	php := ui.snap.PHP
	if php == "" {
		php = "not configured"
	}
	return widgets.SidebarFooter{
		Label:     "ENVIRONMENT",
		Primary:   fmt.Sprintf("%d of %d services running", ui.snap.runningCount(), ui.snap.installedCount()),
		Secondary: "PHP " + php,
	}
}
