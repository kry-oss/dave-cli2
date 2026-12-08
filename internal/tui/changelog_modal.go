package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/auth"
	"github.com/kry-oss/dave-cli2/internal/changelog"
)

type changelogDismissMsg struct{}

type changelogModal struct {
	entries  []changelog.Entry
	version  string
	lines    []string
	offset   int
	visibleH int
}

func newChangelogModal(entries []changelog.Entry, version string) *changelogModal {
	m := &changelogModal{entries: entries, version: version}
	m.buildLines()
	return m
}

func (m *changelogModal) buildLines() {
	versionStyle := lipgloss.NewStyle().Bold(true).Foreground(colorGreen)
	dateStyle := lipgloss.NewStyle().Foreground(colorMuted)
	bulletStyle := lipgloss.NewStyle().Foreground(colorMuted)

	var lines []string
	for i, e := range m.entries {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, versionStyle.Render(e.Version)+"  "+dateStyle.Render(e.Date))
		for _, c := range e.Changes {
			lines = append(lines, "  "+bulletStyle.Render("•")+" "+c)
		}
	}
	m.lines = lines
}

func (m *changelogModal) update(msg tea.Msg) (*changelogModal, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "enter", "esc", " ", "q":
			auth.SaveLastSeenVersion(m.version) //nolint:errcheck
			return nil, func() tea.Msg { return changelogDismissMsg{} }
		case "j", "down":
			max := len(m.lines) - m.visibleH
			if max < 0 {
				max = 0
			}
			if m.offset < max {
				m.offset++
			}
		case "k", "up":
			if m.offset > 0 {
				m.offset--
			}
		case "pgdown", "ctrl+d":
			m.offset += m.visibleH
			max := len(m.lines) - m.visibleH
			if max < 0 {
				max = 0
			}
			if m.offset > max {
				m.offset = max
			}
		case "pgup", "ctrl+u":
			m.offset -= m.visibleH
			if m.offset < 0 {
				m.offset = 0
			}
		}
	}
	return m, nil
}

func (m *changelogModal) render(width, height int) string {
	const hPad = 2

	modalW := max(72, width*80/100)
	if width-4 < modalW {
		modalW = width - 4
	}
	if modalW < 40 {
		modalW = 40
	}
	innerW := modalW - hPad*2 - 2 // subtract border width

	// overhead: border(2) + padding(2) + title(1) + blank(1) + blank(1) + footer(1) = 8
	const overhead = 8
	maxH := height - 4
	if maxH < overhead+2 {
		maxH = overhead + 2
	}
	contentH := maxH - overhead
	m.visibleH = contentH

	// Title bar
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(innerW)
	title := titleStyle.Render(fmt.Sprintf(" What's new in %s", m.version))

	// Visible slice of lines
	lo := m.offset
	hi := lo + contentH
	if hi > len(m.lines) {
		hi = len(m.lines)
	}
	lineStyle := lipgloss.NewStyle().Width(innerW).Background(colorDark)
	contentLines := make([]string, contentH)
	for i := range contentH {
		if lo+i < hi {
			contentLines[i] = lineStyle.Render(m.lines[lo+i])
		} else {
			contentLines[i] = lineStyle.Render("")
		}
	}
	content := strings.Join(contentLines, "\n")

	// Footer
	footerLeft := fgMuted + "enter to continue" + fgReset
	footerRight := ""
	if len(m.lines) > contentH {
		footerRight = fgMuted + fmt.Sprintf("%d-%d / %d", lo+1, hi, len(m.lines)) + fgReset
	}
	footerPad := innerW - lipgloss.Width(footerLeft) - lipgloss.Width(footerRight)
	if footerPad < 0 {
		footerPad = 0
	}
	footer := footerLeft + strings.Repeat(" ", footerPad) + footerRight

	body := title + "\n\n" + content + "\n\n" + footer

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlue).
		Background(colorDark).
		Padding(1, hPad).
		Width(modalW).
		Render(body)
}
