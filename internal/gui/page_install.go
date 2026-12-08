package gui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type installKind struct {
	id    string
	label string
}

type installUI struct {
	list widget.List

	kind       string
	kindClicks map[string]*widget.Clickable
	zipPath    widget.Editor
	browse     widget.Clickable
	install    widget.Clickable
	browsing   bool
}

func (p *installUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.kind = "apache"
	p.kindClicks = make(map[string]*widget.Clickable)
	p.zipPath.SingleLine = true
}

func (p *installUI) clicks(gtx layout.Context, ui *UI) {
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
}

func (p *installUI) installPackage(ui *UI) {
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

func installKinds() []installKind {
	return []installKind{
		{id: "apache", label: "Apache"},
		{id: "nginx", label: "Nginx"},
		{id: "php", label: "PHP"},
		{id: "mariadb", label: "MariaDB"},
		{id: "mysql", label: "MySQL"},
		{id: "mailpit", label: "Mailpit"},
		{id: "node", label: "Node.js"},
		{id: "python", label: "Python"},
		{id: "phpmyadmin", label: "phpMyAdmin"},
	}
}

func (p *installUI) layout(gtx layout.Context, ui *UI) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.pageHeader(gtx, "Install Packages", "Extract WorkBench-ready ZIP archives into your local stack.", nil)
		}),
		layout.Rigid(vSpacer(20)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(ui.theme, &p.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return p.installCard(gtx, ui)
			})
		}),
	)
}

func (p *installUI) installCard(gtx layout.Context, ui *UI) layout.Dimensions {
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
