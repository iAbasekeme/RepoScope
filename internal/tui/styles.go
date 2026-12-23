package tui

import (
	"io"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

type styles struct {
	header      lipgloss.Style
	title       lipgloss.Style
	subtitle    lipgloss.Style
	url         lipgloss.Style
	tabActive   lipgloss.Style
	tabInactive lipgloss.Style
	tabBar      lipgloss.Style
	inputBox    lipgloss.Style
	inputFocus  lipgloss.Style
	card        lipgloss.Style
	cardLabel   lipgloss.Style
	cardValue   lipgloss.Style
	dim         lipgloss.Style
	bold        lipgloss.Style
	green       lipgloss.Style
	boldGreen   lipgloss.Style
	yellow      lipgloss.Style
	red         lipgloss.Style
	cyan        lipgloss.Style
	badge       lipgloss.Style
	errBox      lipgloss.Style
	selectedRow lipgloss.Style
	statusBar   lipgloss.Style
	help        lipgloss.Style
}

func newStyles(w io.Writer, noColor bool) styles {
	r := lipgloss.NewRenderer(w)
	if noColor {
		r.SetColorProfile(termenv.Ascii)
	}

	accent := lipgloss.AdaptiveColor{Light: "#0969DA", Dark: "#58A6FF"}
	muted := lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#8B949E"}
	border := lipgloss.AdaptiveColor{Light: "#D0D7DE", Dark: "#30363D"}
	green := lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#3FB950"}
	yellow := lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#D29922"}
	red := lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#F85149"}
	cyan := lipgloss.AdaptiveColor{Light: "#0550AE", Dark: "#79C0FF"}
	selBg := lipgloss.AdaptiveColor{Light: "#EAEEF2", Dark: "#21262D"}

	return styles{
		header:      r.NewStyle().Bold(true).Foreground(accent),
		title:       r.NewStyle().Bold(true),
		subtitle:    r.NewStyle().Foreground(muted),
		url:         r.NewStyle().Foreground(cyan),
		tabActive:   r.NewStyle().Bold(true).Foreground(accent).Padding(0, 2).Border(lipgloss.NormalBorder(), false, false, true, false).BorderForeground(accent),
		tabInactive: r.NewStyle().Foreground(muted).Padding(0, 2).Border(lipgloss.NormalBorder(), false, false, true, false).BorderForeground(border),
		tabBar:      r.NewStyle().MarginBottom(1),
		inputBox:    r.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 1),
		inputFocus:  r.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 1),
		card:        r.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 2).MarginRight(1),
		cardLabel:   r.NewStyle().Foreground(muted),
		cardValue:   r.NewStyle().Bold(true),
		dim:         r.NewStyle().Foreground(muted),
		bold:        r.NewStyle().Bold(true),
		green:       r.NewStyle().Foreground(green),
		boldGreen:   r.NewStyle().Bold(true).Foreground(green),
		yellow:      r.NewStyle().Foreground(yellow),
		red:         r.NewStyle().Foreground(red),
		cyan:        r.NewStyle().Foreground(cyan),
		badge:       r.NewStyle().Foreground(yellow).Bold(true),
		errBox:      r.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(red).Foreground(red).Padding(0, 1),
		selectedRow: r.NewStyle().Background(selBg).Bold(true),
		statusBar:   r.NewStyle().Foreground(muted).Border(lipgloss.NormalBorder(), true, false, false, false).BorderForeground(border),
		help:        r.NewStyle().Foreground(muted),
	}
}
