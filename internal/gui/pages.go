package gui

// initPages prepares the per-page widget state. Every page keeps its own
// clickables and editors so that navigation never loses scroll or input state.
func (ui *UI) initPages() {
	ui.dashboard.init(ui)
	ui.services.init(ui)
	ui.projects.init(ui)
	ui.install.init(ui)
	ui.logs.init(ui)
	ui.settings.init(ui)
}
