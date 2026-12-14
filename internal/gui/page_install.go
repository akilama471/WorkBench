package gui

import (
	"fmt"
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

	kind          string
	kindClicks    map[string]*widget.Clickable
	catalogClicks map[string]*widget.Clickable
	zipPath       widget.Editor
	browse        widget.Clickable
	install       widget.Clickable
	browsing      bool
}

func (p *installUI) init(ui *UI) {
	p.list.Axis = layout.Vertical
	p.kind = "php"
	p.kindClicks = make(map[string]*widget.Clickable)
	p.catalogClicks = make(map[string]*widget.Clickable)
	p.zipPath.SingleLine = true
}

func (p *installUI) clicks(gtx layout.Context, ui *UI) {
	for _, kind := range installKinds() {
		kind := kind
		if clickFor(p.kindClicks, kind.id).Clicked(gtx) {
			p.kind = kind.id
		}
	}
	for _, item := range ui.snap.catalogFor(p.kind) {
		item := item
		if item.Installed {
			continue
		}
		if clickFor(p.catalogClicks, catalogKey(item)).Clicked(gtx) {
			p.installCatalog(ui, item)
		}
	}
	if p.browse.Clicked(gtx) {
		p.browsing = true
		ui.startDialog("zip")
	}
	if p.install.Clicked(gtx) {
		p.installLocalZip(ui)
	}
}

func (p *installUI) installCatalog(ui *UI, item catalogInfo) {
	id, version := item.ID, item.Version
	ui.request(catalogKey(item), func(c *controller) *outcome {
		return c.installCatalogPackage(id, version)
	})
}

func (p *installUI) installLocalZip(ui *UI) {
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

func catalogKey(item catalogInfo) string {
	return "install:catalog:" + item.ID + ":" + item.Version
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
			return ui.pageHeader(gtx, "Install Packages", "Install a vetted build from the built-in catalog, or extract a local ZIP archive.", nil)
		}),
		layout.Rigid(vSpacer(20)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(ui.theme, &p.list).Layout(gtx, 2, func(gtx layout.Context, index int) layout.Dimensions {
				var w layout.Widget
				switch index {
				case 0:
					w = func(gtx layout.Context) layout.Dimensions { return p.catalogCard(gtx, ui) }
				default:
					w = func(gtx layout.Context) layout.Dimensions { return p.installCard(gtx, ui) }
				}
				if index > 0 {
					return layout.Inset{Top: 16}.Layout(gtx, w)
				}
				return w(gtx)
			})
		}),
	)
}

func (p *installUI) catalogCard(gtx layout.Context, ui *UI) layout.Dimensions {
	items := ui.snap.catalogFor(p.kind)

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return ui.txt(17, fontSemiBold, pal.Text, "Available packages").Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.pill(gtx, pillInfo, "Built-in catalog")
					}),
				)
			}),
			layout.Rigid(vSpacer(4)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(12, fontNormal, pal.TextMuted, "Downloads are verified against the SHA-256 checksum bundled with WorkBench before installation.")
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
			layout.Rigid(vSpacer(16)),
		}

		switch {
		case !ui.snap.CatalogLoaded:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(material.Loader(ui.theme).Layout),
					layout.Rigid(hSpacer(10)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.txt(12, fontNormal, pal.TextMuted, "Loading package catalog…").Layout(gtx)
					}),
				)
			}))
		case len(items) == 0:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(13, fontNormal, pal.TextMuted, fmt.Sprintf("No %s package is available for this platform yet.", serviceLabel(p.kind)))
				l.MaxLines = 2
				return l.Layout(gtx)
			}))
		default:
			for i, item := range items {
				item := item
				if i > 0 {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 12, Bottom: 12}.Layout(gtx, ui.divider)
					}))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.catalogRow(gtx, ui, item)
				}))
			}
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (p *installUI) catalogRow(gtx layout.Context, ui *UI, item catalogInfo) layout.Dimensions {
	key := catalogKey(item)
	busy := ui.busy[key]

	meta := item.Platform + "/" + item.Arch
	if item.Type != "" {
		meta = item.Type + " · " + meta
	}

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					title := item.Name
					if title == "" {
						title = serviceLabel(item.ID)
					}
					return ui.txt(15, fontSemiBold, pal.Text, title+" "+item.Version).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := ui.txt(11, fontNormal, pal.TextMuted, meta)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		}),
		layout.Rigid(hSpacer(16)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if item.Installed {
				return ui.pill(gtx, pillSuccess, "Installed")
			}
			if busy {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(material.Loader(ui.theme).Layout),
					layout.Rigid(hSpacer(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return ui.txt(12, fontNormal, pal.TextMuted, "Downloading…").Layout(gtx)
					}),
				)
			}
			return ui.button(gtx, clickFor(p.catalogClicks, key), "Install", btnPrimary, true)
		}),
	)
}

func (p *installUI) installCard(gtx layout.Context, ui *UI) layout.Dimensions {
	busy := ui.busy["settings:install"]

	return ui.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.txt(17, fontSemiBold, pal.Text, "Install from a local ZIP").Layout(gtx)
			}),
			layout.Rigid(vSpacer(4)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := ui.txt(12, fontNormal, pal.TextMuted, "Extract a WorkBench-ready ZIP archive into the runtime folder.")
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
			layout.Rigid(vSpacer(14)),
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
