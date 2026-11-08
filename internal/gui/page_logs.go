package gui

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
)

type logTab struct {
	id    string
	label string
}

var logTabs = []logTab{
	{id: "application", label: "Application"},
	{id: "apache_error", label: "Apache error"},
	{id: "apache_access", label: "Apache access"},
	{id: "mariadb", label: "MariaDB"},
	{id: "mysql", label: "MySQL"},
}

type logsUI struct {
	list    widget.List
	refresh widget.Clickable
	tabs    []widget.Clickable

	tab int
}

func (p *logsUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.tabs = make([]widget.Clickable, len(logTabs))
	p.list.ScrollToEnd = true
}

func (p *logsUI) currentID() string {
	if p.tab < 0 || p.tab >= len(logTabs) {
		return logTabs[0].id
	}
	return logTabs[p.tab].id
}

func (p *logsUI) load(ui *UI, id string) {
	ui.request("logs:"+id, func(c *controller) *outcome {
		c.readLog(id)
		return nil
	})
}

// ensure loads the selected log the first time it is opened.
func (p *logsUI) ensure(ui *UI) {
	id := p.currentID()
	if ui.snap.log(id).Loaded {
		return
	}
	p.load(ui, id)
}

// reload re-reads the selected log, keeping the view pinned to the tail.
func (p *logsUI) reload(ui *UI) {
	p.list.Position = layout.Position{}
	p.load(ui, p.currentID())
}

func (p *logsUI) clicks(gtx layout.Context, ui *UI) {
	for i := range p.tabs {
		if p.tabs[i].Clicked(gtx) && p.tab != i {
			p.tab = i
			p.list.Position = layout.Position{}
			p.ensure(ui)
		}
	}
	if p.refresh.Clicked(gtx) {
		p.reload(ui)
	}
}

func (p *logsUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	id := p.currentID()
	doc := ui.snap.log(id)
	path := ui.snap.LogPaths[id]

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Logs", "Read-only tails of the most recent 200 lines (up to 64 KB).", func(gtx layout.Context) layout.Dimensions {
				return ui.button(gtx, &p.refresh, "Refresh", btnSecondary, !ui.busy["logs:"+id])
			})
		}),
		layout.Rigid(vSpacer(18)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return p.tabRow(gtx, ui)
		}),
		layout.Rigid(vSpacer(12)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := ui.mono(10, pal.TextMuted, path)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
		layout.Rigid(vSpacer(8)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
				switch {
				case !doc.Loaded:
					return ui.loadingView(gtx, "Reading log file…")
				case doc.Err != "":
					return ui.emptyState(gtx, ui.icons.err, "Could not read this log", doc.Err, nil)
				case doc.Missing:
					return ui.emptyState(gtx, ui.icons.info, "Log file not created yet", "WorkBench looked for "+path+". It appears after the service has produced output.", nil)
				case len(doc.Lines) == 0:
					return ui.emptyState(gtx, ui.icons.info, "Log is empty", "No output has been written to "+path+" yet.", nil)
				default:
					return p.lines(gtx, ui, doc.Lines)
				}
			})
		}),
	)
}

func (p *logsUI) tabRow(gtx layout.Context, ui *UI) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(logTabs))
	for i, tab := range logTabs {
		i, tab := i, tab
		if i > 0 {
			children = append(children, layout.Rigid(hSpacer(4)))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			selected := p.tab == i
			return p.tabs[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						size := gtx.Constraints.Min
						if selected {
							fillRectAt(gtx, image.Rect(0, size.Y-gtx.Dp(2), size.X, size.Y), pal.Primary)
						}
						return layout.Dimensions{Size: size}
					},
					func(gtx layout.Context) layout.Dimensions {
						fg := pal.TextMuted
						if selected {
							fg = pal.Primary
						}
						return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := ui.txt(12, fontMedium, fg, tab.label)
							l.MaxLines = 1
							return l.Layout(gtx)
						})
					},
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (p *logsUI) lines(gtx layout.Context, ui *UI, lines []string) layout.Dimensions {
	width := unit.Dp(44)
	return p.list.Layout(gtx, len(lines), func(gtx layout.Context, index int) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(width)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				l := ui.mono(10, pal.TextMuted, fmt.Sprintf("%4d", index+1))
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(hSpacer(12)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return logLine(gtx, ui, lines[index])
			}),
		)
	})
}

func logLine(gtx layout.Context, ui *UI, s string) layout.Dimensions {
	l := ui.mono(11, pal.Text, s)
	l.MaxLines = 1
	return l.Layout(gtx)
}
