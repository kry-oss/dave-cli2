package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

type rootTab int

const (
	rootTabProjects rootTab = iota
	rootTabEnvironments
	rootTabMine
)

// "m" is taken by the Mappings sub-tab inside Projects, so the root tab uses "y".
var rootTabLabels = []string{"[P]rojects", "[E]nvironments", "[Y] My mappings"}

type sessionLoadedMsg struct {
	info *api.SessionInfo
	err  error
}

const roleAdmin = "platform & shared services"

type mainModel struct {
	tab      rootTab
	focused  bool // false = root tab bar has focus; true = sub-model has focus
	projects projectsModel
	envs     envsModel
	mine     mineModel
}

func newMainModel(client *api.Client) mainModel {
	m := mainModel{
		tab:      rootTabProjects,
		focused:  false,
		projects: newProjectsModel(client),
		envs:     newEnvsModel(client),
		mine:     newMineModel(client),
	}
	m.projects.input.Blur() // root tab bar has focus initially
	return m
}

func (m mainModel) init() tea.Cmd {
	client := m.projects.client
	return tea.Batch(
		m.projects.init(),
		func() tea.Msg {
			info, err := client.GetSession()
			return sessionLoadedMsg{info: info, err: err}
		},
	)
}

func (m mainModel) update(msg tea.Msg) (mainModel, tea.Cmd) {
	// Session load — applies to both sub-models regardless of active tab.
	if sl, ok := msg.(sessionLoadedMsg); ok {
		if sl.err == nil && sl.info != nil {
			admin := sl.info.HasRole(roleAdmin)
			m.projects.hasAdminRole = admin
			m.projects.mappings.hasAdminRole = admin
			m.envs.hasAdminRole = admin
			m.mine.hasAdminRole = admin
		}
		return m, nil
	}

	// My-mappings load result — handled whatever tab is active, so a load
	// started before switching tabs is not dropped.
	if ml, ok := msg.(mineLoadedMsg); ok {
		var cmd tea.Cmd
		m.mine, cmd, _ = m.mine.update(ml)
		return m, cmd
	}

	// Non-key messages forward to active sub-model
	if _, ok := msg.(tea.KeyMsg); !ok {
		return m.forwardToActive(msg)
	}

	key := msg.(tea.KeyMsg)

	// Global p/e shortcuts — switch root tabs from anywhere unless a text input is active.
	textInputActive := m.focused && ((m.tab == rootTabProjects && m.projects.isTextInputActive()) ||
		(m.tab == rootTabEnvironments && m.envs.isTextInputActive()) ||
		(m.tab == rootTabMine && m.mine.isTextInputActive()))
	if !textInputActive {
		switch key.String() {
		case "p":
			if m.tab != rootTabProjects {
				m.tab = rootTabProjects
				m.focused = false
			} else if !m.focused {
				m.focused = true
				m.projects.input.Focus()
			}
			return m, nil
		case "e":
			if m.tab != rootTabEnvironments {
				m.tab = rootTabEnvironments
				m.focused = false
				var cmd tea.Cmd
				m.envs, cmd = m.envs.ensureLoaded()
				return m, cmd
			} else if !m.focused {
				m.focused = true
			}
			return m, nil
		case "y":
			if m.tab != rootTabMine {
				m.tab = rootTabMine
				m.focused = false
				var cmd tea.Cmd
				m.mine, cmd = m.mine.ensureLoaded()
				return m, cmd
			} else if !m.focused {
				m.focused = true
			}
			return m, nil
		}
	}

	// Root tab bar has focus
	if !m.focused {
		switch key.String() {
		case "left":
			switch m.tab {
			case rootTabMine:
				m.tab = rootTabEnvironments
				var cmd tea.Cmd
				m.envs, cmd = m.envs.ensureLoaded()
				return m, cmd
			default:
				m.tab = rootTabProjects
			}
		case "right":
			switch m.tab {
			case rootTabProjects:
				m.tab = rootTabEnvironments
				var cmd tea.Cmd
				m.envs, cmd = m.envs.ensureLoaded()
				return m, cmd
			default:
				m.tab = rootTabMine
				var cmd tea.Cmd
				m.mine, cmd = m.mine.ensureLoaded()
				return m, cmd
			}
		case "down", "enter":
			m.focused = true
			switch m.tab {
			case rootTabProjects:
				m.projects.input.Focus()
			case rootTabEnvironments:
				var cmd tea.Cmd
				m.envs, cmd = m.envs.ensureLoaded()
				return m, cmd
			case rootTabMine:
				var cmd tea.Cmd
				m.mine, cmd = m.mine.ensureLoaded()
				return m, cmd
			}
		}
		return m, nil
	}

	// Sub-model has focus — delegate
	switch m.tab {
	case rootTabProjects:
		var cmd tea.Cmd
		var back bool
		m.projects, cmd, back = m.projects.update(msg)
		if back {
			m.focused = false
			m.projects.input.Blur()
		}
		return m, cmd
	case rootTabEnvironments:
		var cmd tea.Cmd
		var back bool
		m.envs, cmd, back = m.envs.update(msg)
		if back {
			m.focused = false
		}
		return m, cmd
	case rootTabMine:
		var cmd tea.Cmd
		var back bool
		m.mine, cmd, back = m.mine.update(msg)
		if back {
			m.focused = false
		}
		return m, cmd
	}
	return m, nil
}

func (m mainModel) forwardToActive(msg tea.Msg) (mainModel, tea.Cmd) {
	switch m.tab {
	case rootTabProjects:
		var cmd tea.Cmd
		m.projects, cmd, _ = m.projects.update(msg)
		return m, cmd
	case rootTabEnvironments:
		var cmd tea.Cmd
		m.envs, cmd, _ = m.envs.update(msg)
		return m, cmd
	case rootTabMine:
		var cmd tea.Cmd
		m.mine, cmd, _ = m.mine.update(msg)
		return m, cmd
	}
	return m, nil
}

func (m mainModel) headerText() string {
	if len(m.projects.projects) > 0 {
		return fmt.Sprintf("  DAVE  (%d projects)", len(m.projects.projects))
	}
	return "  DAVE"
}

func (m mainModel) renderRootTabBar(width int) string {
	var parts []string
	for i, label := range rootTabLabels {
		if rootTab(i) == m.tab {
			if !m.focused {
				parts = append(parts, styleTabActive.Render(label))
			} else {
				parts = append(parts, styleTabActive.Foreground(colorMuted).Render(label))
			}
		} else {
			parts = append(parts, styleTab.Render(label))
		}
	}
	sep := lipgloss.NewStyle().Background(colorTabBg).Render("  ")
	return styleTabBar.Width(width).Render(sep + strings.Join(parts, sep))
}

func (m mainModel) view(width, height int) string {
	header := styleHeader.Width(width).Render(m.headerText())
	rootBar := m.renderRootTabBar(width)

	subHeight := height - 2
	if subHeight < 0 {
		subHeight = 0
	}

	var subView string
	switch m.tab {
	case rootTabProjects:
		subView = m.projects.view(width, subHeight)
	case rootTabEnvironments:
		subView = m.envs.view(width, subHeight)
	case rootTabMine:
		subView = m.mine.view(width, subHeight, m.focused)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, rootBar, subView)
}
