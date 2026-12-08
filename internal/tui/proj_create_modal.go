package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/lipgloss"
)

func renderProjCreateModal(m *projCreateModal, spin spinner.Model, width int) string {
	inner := width - 2

	const (
		bgBlueDim = "\033[48;2;30;60;120m" // muted blue for focused fields
		bgRedDupe = "\033[48;2;80;20;20m"  // lighter red for duplicate ID bg
		labelW    = 14
	)

	bg := colorDark
	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(inner)

	inputW := inner - labelW

	rawPad := func(content string, visibleW int) string {
		pad := inner - visibleW
		if pad < 0 {
			pad = 0
		}
		return bgDark + content + strings.Repeat(" ", pad) + fgReset
	}

	renderField := func(label, value string, pos int, focused bool, invalid bool) string {
		var fieldBg, labelFg string
		var displayText string
		var visibleLen int

		if invalid {
			fieldBg = bgRedDupe
		} else {
			fieldBg = bgBar
		}
		if focused {
			labelFg = fgWhite
			before := value[:pos]
			after := value[pos:]
			displayText = before + "\u2588" + after
			visibleLen = len(value) + 1
		} else {
			labelFg = fgMuted
			displayText = value
			visibleLen = len(value)
		}
		inputPad := inputW - visibleLen
		if inputPad < 0 {
			inputPad = 0
		}
		content := bgDark + labelFg + fmt.Sprintf("%-*s", labelW, label+":") +
			fieldBg + fgWhite + displayText + bgDark + strings.Repeat(" ", inputPad)
		return rawPad(content, inner)
	}

	blank := fullLine.Render("")
	var lines []string

	lines = append(lines, titleBar.Render(" Create Project"))
	lines = append(lines, blank)

	// ID field
	idInvalid := m.isDuplicate() || m.idTooShort()
	lines = append(lines, renderField("ID", m.id, m.idPos, m.focused == projCreateFieldID, idInvalid))
	if m.isDuplicate() {
		errLine := bgDark + fgRed + "  ID already exists" + bgDark
		lines = append(lines, rawPad(errLine, inner))
	} else if m.idTooShort() && len(m.id) > 0 {
		errLine := bgDark + fgRed + "  ID must be at least 3 characters" + bgDark
		lines = append(lines, rawPad(errLine, inner))
	}
	lines = append(lines, blank)

	// Repository field
	lines = append(lines, renderField("Repository", m.repository, m.repoPos, m.focused == projCreateFieldRepository, false))
	lines = append(lines, blank)

	// Service Name field
	lines = append(lines, renderField("Service Name", m.serviceName, m.snPos, m.focused == projCreateFieldServiceName, false))
	lines = append(lines, blank)

	// Error
	if m.err != nil {
		errContent := bgDark + fgRed + fmt.Sprintf("  %v", m.err) + bgDark
		lines = append(lines, rawPad(errContent, inner))
		lines = append(lines, blank)
	}

	// Create button (lower left)
	btnFocused := m.focused == projCreateFieldButton
	ready := m.isReady()
	var btnLabel string
	if m.saving {
		btnLabel = "  " + spin.View() + " Saving...  "
	} else {
		btnLabel = "  Create  "
	}
	var btnStr string
	switch {
	case btnFocused:
		btnStr = bgBlueDim + fgWhite + btnLabel + bgDark + fgReset
	case ready:
		btnStr = bgDark + fgWhite + btnLabel + fgReset
	default:
		btnStr = bgDark + fgMuted + btnLabel + fgReset
	}
	lines = append(lines, rawPad(btnStr, len(btnLabel)))

	// Footer
	const footerText = "esc to close"
	footerPad := inner - len(footerText)
	if footerPad < 0 {
		footerPad = 0
	}
	lines = append(lines, blank)
	lines = append(lines, fullLine.Render(strings.Repeat(" ", footerPad)+fgMuted+footerText+fgReset))

	body := strings.Join(lines, "\n")
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlue).
		Background(bg).
		Padding(1, 0).
		Width(width - 2).
		Render(body)
}
