package tui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type exitDialogModel struct {
	focused int // 0 = Exit, 1 = Logout and exit
}

func (m *exitDialogModel) render(modalWidth int) string {
	const hPad = 2
	innerW := modalWidth - hPad*2
	if innerW < 24 {
		innerW = 24
	}

	banner := lipgloss.NewStyle().
		Background(colorBlue).
		Foreground(lipgloss.Color("#FFFFFF")).
		Bold(true).
		Width(innerW).
		Render("  Exit DAVE")

	text := fgWhite + "How would you like to exit?" + fgReset

	exitStyle := lipgloss.NewStyle().Foreground(colorWhite).Bold(true)
	logoutStyle := lipgloss.NewStyle().Foreground(colorWhite).Bold(true)
	if m.focused == 0 {
		exitStyle = exitStyle.Background(colorBlue)
	} else {
		logoutStyle = logoutStyle.Background(colorBlue)
	}
	exitBtn := exitStyle.Render("  Exit  ")
	logoutBtn := logoutStyle.Render("  Logout and exit  ")
	buttons := exitBtn + "  " + logoutBtn
	pad := innerW - lipgloss.Width(buttons)
	if pad < 0 {
		pad = 0
	}
	body := text + "\n\n" + strings.Repeat(" ", pad) + buttons

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlue).
		Background(colorDark).
		Padding(1, hPad).
		Width(modalWidth).
		Render(banner + "\n\n" + body)
}

func deleteSession() {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return
	}
	os.Remove(filepath.Join(homeDir, ".dave/session"))
}
