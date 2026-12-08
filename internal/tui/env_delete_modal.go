package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/lipgloss"
)

func renderEnvDeleteModal(m *envDeleteModal, spin spinner.Model, width int) string {
	inner := width - 2

	const labelW = 4 // "ID:"

	bg := colorDark
	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorRed).Width(inner)

	inputW := inner - labelW

	rawPad := func(content string, visibleW int) string {
		pad := inner - visibleW
		if pad < 0 {
			pad = 0
		}
		return bgDark + content + strings.Repeat(" ", pad) + fgReset
	}

	blank := fullLine.Render("")
	var lines []string

	lines = append(lines, titleBar.Render(" Delete Environment"))
	lines = append(lines, blank)

	warnText := "  This action cannot be undone."
	lines = append(lines, rawPad(bgDark+fgRed+warnText+bgDark, len(warnText)))
	lines = append(lines, blank)

	instrText := fmt.Sprintf("  Type \"%s\" to confirm deletion:", m.envID)
	lines = append(lines, rawPad(bgDark+fgWhite+instrText+bgDark, len(instrText)))
	lines = append(lines, blank)

	// Input field
	inputFocused := m.focused == envDeleteFieldInput
	var labelFg, fieldBg, inputText string
	var visibleLen int
	if inputFocused {
		labelFg = fgWhite
		fieldBg = bgBar
		before := m.input[:m.inputPos]
		after := m.input[m.inputPos:]
		inputText = before + "\u2588" + after
		visibleLen = len(m.input) + 1
	} else {
		labelFg = fgMuted
		fieldBg = bgBar
		inputText = m.input
		visibleLen = len(m.input)
	}
	inputPad := inputW - visibleLen
	if inputPad < 0 {
		inputPad = 0
	}
	inputContent := bgDark + labelFg + fmt.Sprintf("%-*s", labelW, "ID:") +
		fieldBg + fgWhite + inputText + bgDark + strings.Repeat(" ", inputPad)
	lines = append(lines, rawPad(inputContent, inner))
	lines = append(lines, blank)

	// Error
	if m.err != nil {
		errContent := bgDark + fgRed + fmt.Sprintf("  %v", m.err) + bgDark
		lines = append(lines, rawPad(errContent, inner))
		lines = append(lines, blank)
	}

	// Insufficient rights warning
	if !m.hasAdminRole {
		lines = append(lines, lipgloss.NewStyle().Background(colorDark).Foreground(colorRed).Width(inner).
			Render("  Insufficient rights, please contact the platform team!"))
		lines = append(lines, blank)
	}

	// Delete button
	confirmed := m.input == m.envID
	var deleteBtnText string
	if m.loading {
		deleteBtnText = "  " + spin.View() + " Deleting...  "
	} else {
		deleteBtnText = "  Delete environment  "
	}
	var deleteBtn string
	switch {
	case !m.hasAdminRole:
		deleteBtn = bgDark + fgMuted + deleteBtnText + bgDark
	case m.focused == envDeleteFieldButton && confirmed:
		deleteBtn = bgRed + fgWhite + deleteBtnText + bgDark
	case confirmed:
		deleteBtn = bgDark + fgRed + deleteBtnText + bgDark
	default:
		deleteBtn = bgDark + fgMuted + deleteBtnText + bgDark
	}
	lines = append(lines, rawPad(deleteBtn+strings.Repeat(" ", inner-len(deleteBtnText)), inner))

	// Footer
	const footerText = "esc to cancel"
	footerPad := inner - len(footerText)
	if footerPad < 0 {
		footerPad = 0
	}
	lines = append(lines, blank)
	lines = append(lines, fullLine.Render(strings.Repeat(" ", footerPad)+fgMuted+footerText+fgReset))

	body := strings.Join(lines, "\n")
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorRed).
		Background(bg).
		Padding(1, 0).
		Width(width - 2).
		Render(body)
}
