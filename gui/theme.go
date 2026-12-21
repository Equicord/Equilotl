//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	_ "embed"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed fonts/Inter-Regular.ttf
var interRegularBytes []byte

//go:embed fonts/Inter-SemiBold.ttf
var interSemiBoldBytes []byte

//go:embed icon.png
var iconBytes []byte

func themeColor(light, dark string) s.Color {
	return s.LightDark(s.Hex(light), s.Hex(dark))
}

var (
	bg0       = themeColor("#fafafa", "#121212")
	bg1       = themeColor("#ffffff", "#0a0a0a")
	bgCurrent = themeColor("#f5f5f5", "#171717")
	bg3       = themeColor("#e5e5e5", "#262626")
	bg5       = themeColor("#d4d4d4", "#404040")
	bgYellow  = themeColor("#fff5df", "#1b1108")
	bgRed     = themeColor("#ffe9eb", "#1c090a")

	fg0       = themeColor("#262626", "#e5e5e5")
	fg1       = themeColor("#0a0a0a", "#ffffff")
	border    = fg0.Alpha(0.4)
	separator = fg0.Alpha(0.145)
	grey0     = themeColor("#737373", "#737373")
	grey1     = themeColor("#525252", "#a1a1a1")
	grey2     = themeColor("#404040", "#d4d4d4")

	purple = themeColor("#171717", "#ffffff")
	red    = themeColor("#ba252b", "#ff6568")
	yellow = themeColor("#885408", "#fff085")
	green  = themeColor("#167442", "#7bf1a8")
	aqua   = themeColor("#167442", "#7bf1a8")
	blue   = themeColor("#245db8", "#79afff")
	black  = s.RGB(0, 0, 0)

	semibold = s.FontWeight(s.Semibold)
	small    = textSize(18)
	body     = textSize(20)

	colorTransition = ui.Animate(&ui.Transition{
		Colors:    true,
		Animation: ui.Animation{Duration: 140 * time.Millisecond},
	})
)

func equilotlTheme(theme *ui.Theme) *ui.Theme {
	theme.Font = "Inter"
	theme.FontSize = 17
	theme.Background = bg1
	theme.Surface = bg3
	theme.SurfaceHover = bg5
	theme.SurfacePressed = bgCurrent
	theme.Text = fg0
	theme.TextMuted = grey0
	theme.Border = border
	theme.Accent = purple
	theme.AccentHover = purple.Mix(black, 0.12)
	theme.AccentPressed = purple.Mix(black, 0.22)
	theme.AccentText = bg0
	theme.Danger = red
	theme.Warning = yellow
	theme.Success = green
	theme.Focus = purple
	theme.Selection = purple.Alpha(0.3)
	theme.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 10,
		ThumbWidth: 6,
		Track:      bg0.Alpha(0.5),
		Thumb:      bg3,
		Hover:      bg5,
		Active:     grey0,
	}
	return theme
}

func applyTheme(c *ui.Context) {
	c.SetThemes(equilotlTheme(ui.LightTheme()), equilotlTheme(ui.DarkTheme()))
	c.SetTooltipStyle(s.Of(
		small, s.TextColor(fg1), s.Background(bg0),
		s.BorderColor(border), s.BorderWidth(1), s.Radius(8), s.Padding(8, 10),
	))
}

func themeSwitcher() {
	button := ui.ButtonBase().Label("Theme").Tooltip("Change theme").Style(
		s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(8),
		s.TextColor(grey2), s.Cursor(s.CursorPointer), colorTransition,
		s.Hover(s.Background(bg3), s.TextColor(fg1)),
	)
	button.Children(func() { icon("contrast", 22) })
	button.PopoverMenuButton(func(m *ui.Menu) {
		current := mygo.Theme.Source()
		option := func(label string, source mygo.ThemeSource) {
			m.Item(label).Radio(current == source).OnClick(func() {
				mygo.Theme.SetSource(source)
			})
		}
		option("System", mygo.ThemeSystem)
		option("Light", mygo.ThemeLight)
		option("Dark", mygo.ThemeDark)
	}, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: s.End},
	})
}

// The original installer sized Inter by its line height, including ascenders and descenders.
func textSize(height float32) s.Attr {
	return s.Of(s.FontSize(height*0.83), s.FixedLineHeight(height))
}

func filledButton(accent s.Color) s.Attr {
	return s.Of(
		s.TextColor(bg0), s.Background(accent), s.BorderWidth(0),
		s.Hover(s.Background(accent.Mix(black, 0.12))),
		s.Pressed(s.Background(accent.Mix(black, 0.22))),
	)
}

func button(label string, accent s.Color, click func()) ui.Element {
	return ui.Button(label).OnClick(click).Style(
		body, semibold, s.Height(40), s.Padding(0, 8), s.Radius(10),
		filledButton(accent), colorTransition,
	)
}

func secondaryButton(label string, click func()) ui.Element {
	return ui.Button(label).OnClick(click).Style(
		body, semibold, s.Height(40), s.Padding(0, 8), s.Radius(10),
		s.TextColor(fg0), s.BorderWidth(1.5), s.BorderColor(border), colorTransition,
	)
}

func link(label, tip string, click func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(click).Tooltip(tip).TooltipFollowsPointer().Style(
		s.TextColor(blue), s.Background(s.Transparent), s.BorderWidth(0),
		s.Padding(2, 4), s.Gap(4), s.Radius(6), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(blue.Alpha(0.16))),
		s.Pressed(s.Background(blue.Alpha(0.25))), colorTransition,
	).Children(func() {
		ui.Text(label)
	})
}

func urlLinkBase(label, url, tip string) ui.Element {
	c := ui.Current()
	open := func() { c.OpenURL(url) }
	return link(label, tip, open).ContextMenu(func(m *ui.Menu) {
		m.Item(url).Disabled(true)
		m.Separator()
		m.Item("Open in browser").OnClick(open)
		m.Item("Copy link").OnClick(func() {
			c.WriteClipboard(url)
			c.Toast("Link copied")
		})
	})
}

func urlLink(label, url string) ui.Element {
	return urlLinkBase(label, url, url).Children(func() { icon("open_in_new", 15) })
}

func supportLink(url string) {
	ui.Row().Style(body, s.Gap(2), s.Wrap(true)).Children(func() {
		ui.Text("If this issue persists, visit")
		urlLink("our support page", url).Style(semibold, s.Padding(2, 3))
	})
}

func calloutBase(accent, background s.Color) ui.Element {
	return ui.Column().Style(
		s.Background(background), s.BorderColor(accent), s.BorderWidth(2),
		s.Padding(12, 16), s.Gap(8), s.Radius(12), s.NoShrink(true),
	)
}

func callout(title, message string, accent, background s.Color, extra func()) {
	calloutBase(accent, background).Children(func() {
		ui.Text(title).Style(body, semibold, s.TextColor(accent))
		ui.Text(message).Style(body, s.TextColor(fg1))
		if extra != nil {
			ui.Column().Style(s.MarginTop(12), s.Gap(24), s.Align(s.Start)).Children(extra)
		}
	})
}
