//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	"cmp"
	"equilotl/installer"
	"equilotl/log"
	path "path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	installRowMinHeight  = 70
	installRowStackWidth = 600
)

func (a *app) visibleInstalls() []*installer.DiscordInstall {
	phoenix := a.runtimeTab.Get() == 1
	var visible []*installer.DiscordInstall
	for _, d := range a.installs.Get() {
		if d.IsPhoenix() == phoenix {
			visible = append(visible, d)
		}
	}
	return visible
}

func (a *app) selectVisible() *installer.DiscordInstall {
	installs := a.visibleInstalls()
	if previous := a.selected.Peek(); previous != nil {
		if match := installer.FindInstallByPath(installs, previous.Path, a.runtimeTab.Peek() == 1); match != nil {
			a.selected.Set(match)
			return match
		}
	}
	if len(installs) > 0 {
		a.selected.Set(installs[0])
	} else {
		a.selected.Set(nil)
	}
	return nil
}

func (a *app) refresh() *installer.DiscordInstall {
	installs := installer.FindDiscords()
	for _, dir := range a.custom {
		for _, d := range installer.ParseCustomInstalls(dir) {
			if installer.FindInstallByPath(installs, d.Path, d.IsPhoenix()) == nil {
				installs = append(installs, d)
			}
		}
	}
	channels := []string{"stable", "ptb", "canary", "dev", "development"}
	slices.SortFunc(installs, func(a, b *installer.DiscordInstall) int {
		order := cmp.Compare(slices.Index(channels, a.Branch), slices.Index(channels, b.Branch))
		if order != 0 {
			return order
		}
		return cmp.Compare(a.Path, b.Path)
	})
	c := ui.Current()
	a.health = make(map[*installer.DiscordInstall]*ui.Signal[*installer.InstallHealth])
	for _, d := range installs {
		health := ui.NewSignal[*installer.InstallHealth](nil)
		a.health[d] = health
		if !d.IsPhoenix() && (d.IsPatched || installer.IsDevInstall) {
			go func() {
				result := d.CheckInstall()
				c.Post(func() { health.Set(&result) })
			}()
		} else {
			health.Set(&installer.InstallHealth{})
		}
	}
	initial := a.installs.Peek() == nil
	a.installs.Set(installs)
	if initial && len(installs) > 0 && len(a.visibleInstalls()) == 0 {
		a.runtimeTab.Set(1)
	}
	a.scanDenied.Set(installer.MacDiscordScanDenied)
	return a.selectVisible()
}

func (a *app) moveSelection(step int) {
	if a.busy() {
		return
	}
	installs := a.visibleInstalls()
	index := slices.Index(installs, a.selected.Peek()) + step
	if index >= 0 && index < len(installs) {
		a.selected.Set(installs[index])
	}
}

func (a *app) listHeader() {
	ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
		tabs := ui.Tabs(a.runtimeTab, "Electron", "Phoenix")
		for i := range 2 {
			tabs.Choice(i).Disabled(a.busy).Style(
				body, semibold, s.Padding(10, 16), s.Cursor(s.CursorPointer), colorTransition,
				s.TextColor(grey1), s.Hover(s.Background(bg3)), s.Checked(s.TextColor(fg1)),
			)
		}
		ui.Spacer()
		iconButton("add", "Add custom install", a.pickLocation).
			Disabled(a.busy).Tooltip("Add a custom location not already detected")
		iconButton("refresh", "Refresh", func() { a.refresh() }).
			Disabled(a.busy).Tooltip("Re-scan for Discord installations")
	})
}

func scanDeniedNotice() {
	const message = fullDiskAccessRetry + "\n" +
		"If it's not listed, add Equilotl with (+), enable access, then click Refresh."

	calloutBase(red, bgRed).Children(func() {
		ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Text("Full Disk Access needed to find all Discord installs").Style(body, semibold, s.TextColor(red))
			ui.Spacer()
			fullDiskAccessButton()
		})
		ui.Text(message).Style(body, s.TextColor(fg1))
	})
}

func (a *app) installList(list ui.Element) {
	ui.Shortcut(0, ui.KeyUp, func() { a.moveSelection(-1) })
	ui.Shortcut(0, ui.KeyDown, func() { a.moveSelection(1) })
	ui.Dynamic(func() {
		installs := a.visibleInstalls()
		if len(installs) == 0 && !a.scanDenied.Get() {
			message := "No Electron installs found."
			if a.runtimeTab.Get() == 1 {
				message = "No Phoenix installs found."
			}
			if runtime.GOOS == "linux" {
				message += " Snap is not supported."
			}
			ui.Text(message).Style(body)
		}
		for _, d := range installs {
			a.installRow(list, d)
		}
	})
}

func installStatus(d *installer.DiscordInstall, health installer.InstallHealth) {
	status := func(label, glyph string, color s.Color) {
		ui.Row().Style(s.Gap(8), s.TextColor(color), s.NoShrink(true)).Children(func() {
			icon(glyph, 18)
			ui.Text(label).Style(small)
		})
	}

	switch {
	case health.Issue != "":
		status("Needs repair", "warning", yellow)
	case health.DevRoot != "" && d.IsPatched:
		status("Dev build", "build", blue)
	case d.IsPatched && d.IsOpenAsar():
		status("Equicord + OpenAsar", "check_circle", green)
	case d.IsPatched:
		status("Equicord installed", "check_circle", green)
	case d.IsOpenAsar():
		status("OpenAsar only", "check_circle", aqua)
	default:
		ui.Text("Not installed").Style(small, s.NoShrink(true), s.TextColor(grey2))
	}
}

func runningIndicator() {
	ui.Row().Style(s.Gap(6)).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(green))
		ui.Text("Running").Style(textSize(16), s.TextColor(grey2))
	})
}

func (a *app) installRow(list ui.Element, d *installer.DiscordInstall) {
	c := ui.Current()
	size := c.Size()
	running := ui.NewSignal(false)
	checkRunning := func() {
		go func() {
			active := d.FindRunning() != nil
			c.Post(func() { running.Set(active) })
		}()
	}
	checkRunning()
	ui.OnCleanup(mygo.CurrentWindow().OnFocus(checkRunning))

	name := d.DisplayName()
	if d.IsFlatpak {
		name += " (Flatpak)"
	}
	row := ui.RadioBase(a.selected, d).Label(name).Disabled(a.busy).FocusRingOffset(-2)
	row.Style(
		s.MinHeight(installRowMinHeight), s.Padding(10, 20, 10, 4), s.Gap(14), s.NoShrink(true), s.Radius(7),
		s.Hover(s.Background(bgCurrent)), s.Cursor(s.CursorPointer), colorTransition,
		s.Checked(s.Background(purple.Alpha(0.10))),
	)
	row.Children(func() {
		ui.Box().Style(
			s.Width(4), s.Height(44), s.Radius(2), s.NoShrink(true), colorTransition,
			s.When(func() bool { return a.selected.Get() == d }, s.Background(purple)),
		)
		channelIcon(d.Branch)
		ui.Row().Style(
			s.Grow(1), s.MinWidth(0), s.Gap(14),
			s.When(func() bool { return size.Get().Width < installRowStackWidth },
				s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(5)),
		).Children(func() {
			ui.Column().Style(s.Gap(5), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(13), s.Wrap(true)).Children(func() {
					ui.Text(name).Style(textSize(21), semibold, s.TextColor(fg1))
					ui.Show(running, runningIndicator)
				})
				ui.Text(d.Path).Style(small, s.TextColor(grey2), s.SingleLine(true)).
					TooltipTruncated()
			})
			health := a.health[d]
			ui.Dynamic(func() {
				if result := health.Get(); result != nil {
					installStatus(d, *result)
				}
			})
		})
	})
	folderItems := folderMenu(d.Path)
	row.ContextMenu(func(m *ui.Menu) {
		m.Item("Launch").Disabled(a.busy() || running.Peek()).OnClick(func() {
			a.launch(d)
		})
		m.Separator()
		folderItems(m)
	})
	ui.Watch(func() ui.Size {
		if a.selected.Get() == d {
			return list.Size().Get()
		}
		return ui.Size{}
	}, func(size, _ ui.Size) {
		if size.Height > 0 {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	})
}

func (a *app) launch(target *installer.DiscordInstall) {
	if a.busy() || target.FindRunning() != nil {
		return
	}
	if err := target.Launch(); err != nil {
		a.failure("Failed to launch "+target.DisplayName(), "Please start Discord manually.", err)
		return
	}
	a.refresh()
}

func folderMenu(dir string) func(*ui.Menu) {
	c := ui.Current()
	return func(m *ui.Menu) {
		m.Item("Open folder").OnClick(func() { openFolder(dir) })
		m.Item("Copy path").OnClick(func() {
			c.WriteClipboard(dir)
			c.Toast("Path copied")
		})
	}
}

func openFolder(dir string) {
	if runtime.GOOS == "darwin" && path.Ext(dir) == ".app" {
		dir = path.Join(dir, "Contents")
	}
	if err := mygo.Shell.OpenPath(dir); err != nil {
		log.App.Warn("Failed to open", dir, err)
	}
}

func (a *app) pickLocation() {
	opts := mygo.OpenDialogOptions{
		Parent:    mygo.CurrentWindow(),
		Title:     "Select Discord Install Folder",
		Directory: true,
	}
	if selected := a.selected.Peek(); selected != nil {
		opts.DefaultPath = selected.Path
	}
	if runtime.GOOS == "darwin" {
		opts.Title = "Select Discord App"
		opts.Directory = false
		opts.Filters = []mygo.FileFilter{
			{Name: "Applications", Extensions: []string{"app"}},
		}
		if opts.DefaultPath != "" {
			opts.DefaultPath = path.Dir(opts.DefaultPath)
		}
	}

	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		a.dialog.Set(&dialog{
			title:   "Failed to select Discord install location",
			color:   red,
			details: err.Error(),
		})
		return
	}
	a.addLocations(paths)
}

func (a *app) addLocations(paths []string) {
	if len(paths) == 0 || a.busy() || a.dialog.Peek() != nil {
		return
	}
	var selected *installer.DiscordInstall
	var invalid []string
	for _, dir := range paths {
		matches := installer.ParseCustomInstalls(dir)
		if len(matches) == 0 {
			invalid = append(invalid, dir)
			continue
		}
		selected = matches[0]
		for _, d := range matches {
			if d.IsPhoenix() == (a.runtimeTab.Peek() == 1) {
				selected = d
			}
		}
		if !slices.Contains(a.custom, dir) {
			a.custom = append(a.custom, dir)
		}
	}
	if selected != nil {
		if selected.IsPhoenix() {
			a.runtimeTab.Set(1)
		} else {
			a.runtimeTab.Set(0)
		}
		a.refresh()
		a.selected.Set(installer.FindInstallByPath(a.installs.Peek(), selected.Path, selected.IsPhoenix()))
	}
	if len(invalid) != 0 {
		message := "Choose the base Discord install folder."
		switch runtime.GOOS {
		case "darwin":
			message = "Choose the Discord .app bundle."
		case "linux":
			message += " Snap is not supported."
		}
		a.dialog.Set(&dialog{
			title:   "Invalid Discord location",
			color:   yellow,
			message: message,
			details: strings.Join(invalid, "\n"),
		})
	}
}
