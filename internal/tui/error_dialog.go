package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// errDialogMsg is dispatched whenever a non-401 API error should be shown.
type errDialogMsg struct{ err error }

// showErrCmd returns a Cmd that displays the error dialog. Returns nil for nil errors.
func showErrCmd(err error) tea.Cmd {
	if err == nil {
		return nil
	}
	return func() tea.Msg { return errDialogMsg{err: err} }
}

// renderErrDialog renders a centred error dialog over the existing view.
func renderErrDialog(err error, width int) string {
	const hPad = 2

	modalW := 64
	if width < modalW+8 {
		modalW = width - 8
	}
	if modalW < 32 {
		modalW = 32
	}

	innerW := modalW - hPad*2

	banner := lipgloss.NewStyle().
		Background(colorRed).
		Foreground(lipgloss.Color("#FFFFFF")).
		Bold(true).
		Width(innerW).
		Render("  API ERROR")

	// Word-wrap the error message to innerW chars.
	errText := fmt.Sprintf("%v", err)
	var bodyLines []string
	for _, line := range strings.Split(wordWrap(errText, innerW), "\n") {
		bodyLines = append(bodyLines, fgWhite+line+fgReset)
	}
	body := strings.Join(bodyLines, "\n")

	footerPad := innerW - len("esc to close")
	if footerPad < 0 {
		footerPad = 0
	}
	footer := strings.Repeat(" ", footerPad) + fgMuted + "esc to close" + fgReset

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorRed).
		Background(colorDark).
		Padding(1, hPad).
		Width(modalW).
		Render(banner + "\n\n" + body + "\n\n" + footer)
}

// wordWrap breaks s into lines of at most width visible chars.
func wordWrap(s string, width int) string {
	if width <= 0 {
		return s
	}
	var out strings.Builder
	lineLen := 0
	for _, word := range strings.Fields(s) {
		wl := len([]rune(word))
		if lineLen == 0 {
			out.WriteString(word)
			lineLen = wl
		} else if lineLen+1+wl <= width {
			out.WriteByte(' ')
			out.WriteString(word)
			lineLen += 1 + wl
		} else {
			out.WriteByte('\n')
			out.WriteString(word)
			lineLen = wl
		}
	}
	return out.String()
}
