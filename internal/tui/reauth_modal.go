package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

type reAuthPhase int

const (
	reAuthPhaseConfirm reAuthPhase = iota
	reAuthPhaseLogin
)

type reAuthModal struct {
	client   *api.Client
	phase    reAuthPhase
	btnFocus int // 0 = "Log in", 1 = "Cancel"
	login    loginModel
	retry    tea.Cmd // re-executed after successful login
}

func newReAuthModal(client *api.Client) *reAuthModal {
	return &reAuthModal{client: client, phase: reAuthPhaseConfirm}
}

func (m *reAuthModal) update(msg tea.Msg) (*reAuthModal, tea.Cmd) {
	switch m.phase {
	case reAuthPhaseConfirm:
		if key, ok := msg.(tea.KeyMsg); ok {
			switch key.String() {
			case "left", "right", "tab", "shift+tab":
				m.btnFocus = 1 - m.btnFocus
			case "enter":
				if m.btnFocus == 0 {
					m.phase = reAuthPhaseLogin
					m.login = newLoginModel(m.client)
					return m, m.login.init()
				}
				return nil, nil // Cancel — dismiss
			case "esc":
				return nil, nil // dismiss
			}
		}

	case reAuthPhaseLogin:
		if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" {
			return nil, nil // cancel login, dismiss modal
		}
		var cmd tea.Cmd
		m.login, cmd = m.login.update(msg)
		return m, cmd
	}

	return m, nil
}

func (m *reAuthModal) render(modalWidth int) string {
	const hPad = 2 // horizontal padding per side (Padding(1, 2))
	innerW := modalWidth - hPad*2
	if innerW < 20 {
		innerW = 20
	}

	// Red banner
	banner := lipgloss.NewStyle().
		Background(colorRed).
		Foreground(lipgloss.Color("#FFFFFF")).
		Bold(true).
		Width(innerW).
		Render("  SESSION EXPIRED")

	var body string
	switch m.phase {
	case reAuthPhaseConfirm:
		text := fgWhite + "Your session has expired.\nPlease log in again to continue." + fgReset

		okStyle := lipgloss.NewStyle().Foreground(colorWhite).Bold(true)
		cancelStyle := lipgloss.NewStyle().Foreground(colorWhite).Bold(true)
		if m.btnFocus == 0 {
			okStyle = okStyle.Background(colorBlue)
		} else {
			cancelStyle = cancelStyle.Background(colorBlue)
		}
		okBtn := okStyle.Render("  Log in  ")
		cancelBtn := cancelStyle.Render("  Cancel  ")
		buttons := okBtn + "  " + cancelBtn
		pad := innerW - lipgloss.Width(buttons)
		if pad < 0 {
			pad = 0
		}
		body = text + "\n\n" + strings.Repeat(" ", pad) + buttons

	case reAuthPhaseLogin:
		body = m.login.renderBody()
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorRed).
		Background(colorDark).
		Padding(1, hPad).
		Width(modalWidth).
		Render(banner + "\n\n" + body)
}
