package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

type focusMode int

const (
	focusSearch focusMode = iota
	focusDetail
)

type activeTab int

const (
	tabInfo activeTab = iota
	tabReleases
	tabDeployments
	tabMappings
	tabCount // sentinel — keep last
)

var tabLabels = []string{"[I]nfo", "[R]eleases", "[D]eployments", "[M] Deployment mappings"}

type detailSubFocus int

const (
	subFocusTabBar  detailSubFocus = iota
	subFocusContent                // content area of the active tab has focus
)

type projectsModel struct {
	client          *api.Client
	projects        []api.Project
	filtered        []api.Project
	selectedProject *api.Project
	input           textinput.Model
	spinner         spinner.Model
	cursor          int
	offset          int
	loading         bool
	err             error
	width           int
	height          int
	focus           focusMode
	tab             activeTab
	subFocus        detailSubFocus
	releases        releasesModel
	deployments     deploymentsModel
	mappings        mappingsModel

	createModal         *projCreateModal
	deleteModal         *projDeleteModal
	pendingSelectProjID string
	hasAdminRole        bool
}

type projectsLoadedMsg struct {
	projects []api.Project
	err      error
}

type projCreatedMsg struct {
	projID string
	err    error
}

type projDeletedMsg struct {
	err error
}

// ── Project create modal ───────────────────────────────────────────────────────

const (
	projCreateFieldID = iota
	projCreateFieldRepository
	projCreateFieldServiceName
	projCreateFieldButton
)

type projCreateModal struct {
	id          string
	idPos       int
	repository  string
	repoPos     int
	serviceName string
	snPos       int
	existingIDs []string
	focused     int
	saving      bool
	err         error
}

func (m *projCreateModal) isDuplicate() bool {
	for _, id := range m.existingIDs {
		if id == m.id {
			return true
		}
	}
	return false
}

func (m *projCreateModal) idTooShort() bool {
	return len(strings.TrimSpace(m.id)) < 3
}

func (m *projCreateModal) isReady() bool {
	id := strings.TrimSpace(m.id)
	return id != "" && !m.idTooShort() && !m.isDuplicate()
}

// ── Project delete modal ───────────────────────────────────────────────────────

const (
	projDeleteFieldInput = iota
	projDeleteFieldButton
)

type projDeleteModal struct {
	projectID    string
	input        string
	inputPos     int
	focused      int
	loading      bool
	err          error
	hasAdminRole bool
}

func newProjectsModel(client *api.Client) projectsModel {
	ti := textinput.New()
	ti.Placeholder = "type to filter..."
	ti.Focus()

	s := spinner.New()
	s.Spinner = spinner.Dot

	return projectsModel{
		client:  client,
		loading: true,
		input:   ti,
		spinner: s,
		focus:   focusSearch,
		// releases/deployments/mappings are blank — loaded on demand when navigating to the tab
		releases:    newReleasesModel(client, ""),
		deployments: newDeploymentsModel(client, ""),
		mappings:    newMappingsModel(client),
	}
}

func (m projectsModel) init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		loadProjectsCmd(m.client),
	)
}

func (m projectsModel) update(msg tea.Msg) (projectsModel, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case projectsLoadedMsg:
		m.loading = false
		if msg.err != nil {
			var unauth api.ErrUnauthorized
			if errors.As(msg.err, &unauth) {
				return m, func() tea.Msg { return unauthorizedMsg{} }, false
			}
			return m, showErrCmd(msg.err), false
		}
		m.projects = msg.projects
		m.filtered = msg.projects
		if m.pendingSelectProjID != "" {
			for i, p := range m.projects {
				if p.ID == m.pendingSelectProjID {
					m.cursor = i
					m.offset = 0
					break
				}
			}
			m.pendingSelectProjID = ""
			m.applyFilter()
		}
		return m, nil, false

	case projCreatedMsg:
		if m.createModal != nil {
			m.createModal.saving = false
			if msg.err != nil {
				m.createModal.err = msg.err
			} else {
				m.createModal = nil
				m.pendingSelectProjID = msg.projID
				m.loading = true
				return m, tea.Batch(m.spinner.Tick, loadProjectsCmd(m.client)), false
			}
		}
		return m, nil, false

	case projDeletedMsg:
		if m.deleteModal != nil {
			m.deleteModal.loading = false
			if msg.err != nil {
				m.deleteModal.err = msg.err
			} else {
				m.deleteModal = nil
				m.loading = true
				return m, tea.Batch(m.spinner.Tick, loadProjectsCmd(m.client)), false
			}
		}
		return m, nil, false

	case spinner.TickMsg:
		if m.loading ||
			(m.createModal != nil && m.createModal.saving) ||
			(m.deleteModal != nil && m.deleteModal.loading) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd, false
		}
		// forward to the active sub-model if it needs the tick
		pid := ""
		if m.selectedProject != nil {
			pid = m.selectedProject.ID
		}
		if m.tab == tabReleases && m.releases.isSpinning() {
			var cmd tea.Cmd
			m.releases, cmd, _ = m.releases.update(pid, msg)
			return m, cmd, false
		}
		if m.tab == tabDeployments && m.deployments.isSpinning() {
			var cmd tea.Cmd
			m.deployments, cmd, _ = m.deployments.update(pid, msg)
			return m, cmd, false
		}
		if m.tab == tabMappings && m.mappings.isSpinning() {
			var cmd tea.Cmd
			m.mappings, cmd, _ = m.mappings.update(pid, msg)
			return m, cmd, false
		}

	case branchesLoadedMsg, releasesLoadedMsg, releaseInfoLoadedMsg, releaseMappingsLoadedMsg, releaseDeploymentResultMsg:
		if m.selectedProject != nil {
			var cmd tea.Cmd
			m.releases, cmd, _ = m.releases.update(m.selectedProject.ID, msg)
			return m, cmd, false
		}

	case environmentsLoadedMsg, deploymentsLoadedMsg, deploymentInfoLoadedMsg:
		if m.selectedProject != nil {
			var cmd tea.Cmd
			m.deployments, cmd, _ = m.deployments.update(m.selectedProject.ID, msg)
			return m, cmd, false
		}

	case mappingsLoadedMsg, createModalEnvsLoadedMsg, mappingCreatedMsg, mappingDeletedMsg,
		mappingUpdatedMsg, releasesCheckedMsg, releaseInfoFetchedMsg, deploymentCreatedMsg, buildDispatchedMsg:
		pid := ""
		if m.selectedProject != nil {
			pid = m.selectedProject.ID
		}
		var cmd tea.Cmd
		m.mappings, cmd, _ = m.mappings.update(pid, msg)
		return m, cmd, false

	case tea.KeyMsg:
		if m.deleteModal != nil {
			return m.updateProjDeleteModal(msg)
		}
		if m.createModal != nil {
			return m.updateProjCreateModal(msg)
		}
		switch m.focus {

		case focusSearch:
			switch msg.String() {
			case "up":
				if m.cursor > 0 {
					m.cursor--
					if m.cursor < m.offset {
						m.offset--
					}
				} else {
					return m, nil, true // back to root tab bar
				}
			case "down":
				if m.cursor < len(m.filtered)-1 {
					m.cursor++
					if m.cursor >= m.offset+m.listHeight() {
						m.offset++
					}
				}
			case "enter":
				if len(m.filtered) > 0 {
					p := m.filtered[m.cursor]
					m.selectedProject = &p
					m.focus = focusDetail
					m.tab = tabInfo
					m.subFocus = subFocusTabBar
					m.releases = newReleasesModel(m.client, p.Repository)
					m.deployments = newDeploymentsModel(m.client, p.Repository)
					m.mappings = newMappingsModel(m.client)
					m.mappings.hasAdminRole = m.hasAdminRole
					m.input.Blur()
				}
			case "esc":
				if m.selectedProject != nil {
					m.focus = focusDetail
					m.input.Blur()
				}
			case "ctrl+n":
				ids := make([]string, len(m.projects))
				for i, p := range m.projects {
					ids[i] = p.ID
				}
				m.createModal = &projCreateModal{existingIDs: ids}
				return m, nil, false
			case "ctrl+d":
				if len(m.filtered) > 0 && m.cursor < len(m.filtered) {
					m.deleteModal = &projDeleteModal{projectID: m.filtered[m.cursor].ID, hasAdminRole: m.hasAdminRole}
					return m, nil, false
				}
			default:
				// typing — pass to text input
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				m.applyFilter()
				return m, cmd, false
			}

		case focusDetail:
			switch m.subFocus {
			case subFocusTabBar:
				switch msg.String() {
				case "up":
					m.focus = focusSearch
					m.input.Focus()
					return m, nil, false
				case "f":
					m.focus = focusSearch
					m.input.SetValue("")
					m.applyFilter()
					m.input.Focus()
				case "left":
					if m.tab > 0 {
						m.tab--
					}
					if cmd := m.ensureTabLoaded(); cmd != nil {
						return m, cmd, false
					}
				case "right":
					if m.tab < tabCount-1 {
						m.tab++
					}
					if cmd := m.ensureTabLoaded(); cmd != nil {
						return m, cmd, false
					}
				case "down":
					m.subFocus = subFocusContent
					// Jump directly to the list pane — branches/envs are already
					// auto-loaded and their first item's list pre-fetched.
					switch m.tab {
					case tabReleases:
						m.releases.focus = releasesFocusReleases
					case tabDeployments:
						m.deployments.focus = deploymentsFocusDeployments
					}
					if cmd := m.ensureTabLoaded(); cmd != nil {
						return m, cmd, false
					}
				case "i":
					m.tab = tabInfo
				case "r":
					m.tab = tabReleases
					if cmd := m.ensureTabLoaded(); cmd != nil {
						return m, cmd, false
					}
				case "d":
					m.tab = tabDeployments
					if cmd := m.ensureTabLoaded(); cmd != nil {
						return m, cmd, false
					}
				case "m":
					m.tab = tabMappings
					if cmd := m.ensureTabLoaded(); cmd != nil {
						return m, cmd, false
					}
				case "c":
					if m.tab == tabMappings && m.selectedProject != nil {
						m.subFocus = subFocusContent
						var cmd tea.Cmd
						m.mappings, cmd, _ = m.mappings.update(m.selectedProject.ID, msg)
						return m, cmd, false
					}
				}

			case subFocusContent:
				// Suppress global shortcuts while a child model has a text input focused.
				inputActive := m.tab == tabMappings && m.mappings.isInputActive()
				if !inputActive {
					switch msg.String() {
					case "f":
						m.focus = focusSearch
						m.input.SetValue("")
						m.applyFilter()
						m.input.Focus()
						return m, nil, false
					case "i":
						m.tab = tabInfo
						m.subFocus = subFocusTabBar
						return m, nil, false
					case "r":
						m.tab = tabReleases
						m.subFocus = subFocusTabBar
						if cmd := m.ensureTabLoaded(); cmd != nil {
							return m, cmd, false
						}
						return m, nil, false
					case "d":
						m.tab = tabDeployments
						m.subFocus = subFocusTabBar
						if cmd := m.ensureTabLoaded(); cmd != nil {
							return m, cmd, false
						}
						return m, nil, false
					case "m":
						m.tab = tabMappings
						m.subFocus = subFocusTabBar
						if cmd := m.ensureTabLoaded(); cmd != nil {
							return m, cmd, false
						}
						return m, nil, false
					}
				}
				if m.tab == tabReleases && m.selectedProject != nil {
					var cmd tea.Cmd
					var back bool
					m.releases, cmd, back = m.releases.update(m.selectedProject.ID, msg)
					if back {
						m.subFocus = subFocusTabBar
					}
					return m, cmd, false
				}
				if m.tab == tabDeployments && m.selectedProject != nil {
					var cmd tea.Cmd
					var back bool
					m.deployments, cmd, back = m.deployments.update(m.selectedProject.ID, msg)
					if back {
						m.subFocus = subFocusTabBar
					}
					return m, cmd, false
				}
				if m.tab == tabMappings {
					var cmd tea.Cmd
					var back bool
					pid := ""
					if m.selectedProject != nil {
						pid = m.selectedProject.ID
					}
					m.mappings.knownBranches = m.releases.branches
					if m.selectedProject != nil {
						m.mappings.projectRepo = m.selectedProject.Repository
					}
					m.mappings, cmd, back = m.mappings.update(pid, msg)
					if back {
						m.subFocus = subFocusTabBar
					}
					return m, cmd, false
				}
				// other tabs: up goes back to tab bar
				if msg.String() == "up" {
					m.subFocus = subFocusTabBar
				}
			}
		}
	}

	return m, nil, false
}

// isTextInputActive reports whether a text input field currently has focus,
// meaning global shortcuts should not be intercepted.
func (m projectsModel) isTextInputActive() bool {
	if m.createModal != nil || m.deleteModal != nil {
		return true
	}
	if m.focus == focusSearch {
		return true
	}
	if m.focus == focusDetail && m.tab == tabMappings {
		return m.mappings.isInputActive()
	}
	return false
}

func (m projectsModel) updateProjCreateModal(msg tea.KeyMsg) (projectsModel, tea.Cmd, bool) {
	modal := m.createModal
	key := msg.String()

	if modal.saving {
		return m, nil, false
	}

	if key == "esc" {
		m.createModal = nil
		return m, nil, false
	}

	// Helper to edit a text field
	editField := func(val string, pos int) (string, int) {
		switch key {
		case "backspace":
			if pos > 0 {
				return val[:pos-1] + val[pos:], pos - 1
			}
		case "left":
			if pos > 0 {
				return val, pos - 1
			}
		case "right":
			if pos < len(val) {
				return val, pos + 1
			}
		case "home", "ctrl+a":
			return val, 0
		case "end", "ctrl+e":
			return val, len(val)
		default:
			if len(msg.Runes) > 0 {
				r := string(msg.Runes)
				return val[:pos] + r + val[pos:], pos + len(r)
			}
		}
		return val, pos
	}

	ready := modal.isReady()

	switch modal.focused {
	case projCreateFieldID:
		switch key {
		case "tab", "down":
			modal.focused = projCreateFieldRepository
		case "shift+tab", "up":
			if ready {
				modal.focused = projCreateFieldButton
			} else {
				modal.focused = projCreateFieldServiceName
			}
		default:
			modal.id, modal.idPos = editField(modal.id, modal.idPos)
		}

	case projCreateFieldRepository:
		switch key {
		case "tab", "down":
			modal.focused = projCreateFieldServiceName
		case "shift+tab", "up":
			modal.focused = projCreateFieldID
		default:
			modal.repository, modal.repoPos = editField(modal.repository, modal.repoPos)
		}

	case projCreateFieldServiceName:
		switch key {
		case "tab", "down":
			if modal.isReady() {
				modal.focused = projCreateFieldButton
			} else {
				modal.focused = projCreateFieldID
			}
		case "shift+tab", "up":
			modal.focused = projCreateFieldRepository
		default:
			modal.serviceName, modal.snPos = editField(modal.serviceName, modal.snPos)
		}

	case projCreateFieldButton:
		switch key {
		case "tab", "down":
			modal.focused = projCreateFieldID
		case "shift+tab", "up":
			modal.focused = projCreateFieldServiceName
		case "enter", " ":
			if modal.isReady() {
				modal.saving = true
				modal.err = nil
				id := strings.TrimSpace(modal.id)
				repo := strings.TrimSpace(modal.repository)
				sn := strings.TrimSpace(modal.serviceName)
				m.createModal = modal
				client := m.client
				return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
					err := client.CreateProject(id, repo, sn)
					if err != nil {
						return projCreatedMsg{err: err}
					}
					return projCreatedMsg{projID: id}
				}), false
			}
		}
	}

	m.createModal = modal
	return m, nil, false
}

func (m projectsModel) updateProjDeleteModal(msg tea.KeyMsg) (projectsModel, tea.Cmd, bool) {
	modal := m.deleteModal
	key := msg.String()

	if key == "esc" {
		m.deleteModal = nil
		return m, nil, false
	}

	if modal.loading {
		return m, nil, false
	}

	confirmed := modal.input == modal.projectID

	switch modal.focused {
	case projDeleteFieldInput:
		switch key {
		case "tab", "down", "enter":
			if confirmed && modal.hasAdminRole {
				modal.focused = projDeleteFieldButton
			}
		case "left":
			if modal.inputPos > 0 {
				modal.inputPos--
			}
		case "right":
			if modal.inputPos < len(modal.input) {
				modal.inputPos++
			}
		case "home", "ctrl+a":
			modal.inputPos = 0
		case "end", "ctrl+e":
			modal.inputPos = len(modal.input)
		case "backspace":
			if modal.inputPos > 0 {
				modal.input = modal.input[:modal.inputPos-1] + modal.input[modal.inputPos:]
				modal.inputPos--
			}
		default:
			if len(msg.Runes) > 0 {
				r := string(msg.Runes)
				modal.input = modal.input[:modal.inputPos] + r + modal.input[modal.inputPos:]
				modal.inputPos += len(r)
			}
		}

	case projDeleteFieldButton:
		switch key {
		case "enter", " ":
			if confirmed {
				modal.loading = true
				modal.err = nil
				projID := modal.projectID
				m.deleteModal = modal
				client := m.client
				return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
					err := client.DeleteProject(projID)
					return projDeletedMsg{err: err}
				}), false
			}
		case "tab", "shift+tab", "up", "down":
			modal.focused = projDeleteFieldInput
		}
	}

	m.deleteModal = modal
	return m, nil, false
}

// ensureTabLoaded triggers lazy loading for the current tab if needed.
func (m *projectsModel) ensureTabLoaded() tea.Cmd {
	if m.selectedProject == nil {
		return nil
	}
	switch m.tab {
	case tabReleases:
		if m.releases.branchLoading || len(m.releases.branches) > 0 || m.releases.branchErr != nil {
			return nil
		}
		return m.releases.load(m.selectedProject.ID)
	case tabDeployments:
		if m.deployments.envLoading || len(m.deployments.envs) > 0 || m.deployments.envErr != nil {
			return nil
		}
		return m.deployments.load()
	case tabMappings:
		if m.mappings.loading || len(m.mappings.mappings) > 0 || m.mappings.err != nil {
			return nil
		}
		return m.mappings.load(m.selectedProject.ID)
	}
	return nil
}

func (m *projectsModel) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(m.input.Value()))
	if q == "" {
		m.filtered = m.projects
	} else {
		var filtered []api.Project
		for _, p := range m.projects {
			if strings.Contains(strings.ToLower(p.ID), q) ||
				strings.Contains(strings.ToLower(p.ServiceName), q) ||
				strings.Contains(strings.ToLower(p.Repository), q) {
				filtered = append(filtered, p)
			}
		}
		m.filtered = filtered
	}
	m.cursor = 0
	m.offset = 0
}

// listHeight returns how many project rows can be shown.
// Fixed rows: projectBar(1) + legend(1) = 2
func (m projectsModel) listHeight() int {
	v := m.height - 2
	if v < 1 {
		return 1
	}
	return v
}

// ── rendering ────────────────────────────────────────────────────────────────

func (m projectsModel) view(width, height int) string {
	m.width = width
	m.height = height

	if m.deleteModal != nil {
		legend := styleStatusBar.Width(width).Render("  enter confirm   esc cancel   ctrl+c quit")
		contentHeight := height - 1
		if contentHeight < 1 {
			contentHeight = 1
		}
		inner := width - 8
		if inner > 66 {
			inner = 66
		}
		modalStr := renderProjDeleteModal(m.deleteModal, m.spinner, inner)
		placed := lipgloss.Place(width, contentHeight, lipgloss.Center, lipgloss.Center, modalStr)
		return lipgloss.JoinVertical(lipgloss.Left, placed, legend)
	}

	if m.createModal != nil {
		legend := styleStatusBar.Width(width).Render("  tab next field   ↑↓ navigate   esc close   ctrl+c quit")
		contentHeight := height - 1
		if contentHeight < 1 {
			contentHeight = 1
		}
		inner := width - 8
		if inner > 66 {
			inner = 66
		}
		modalStr := renderProjCreateModal(m.createModal, m.spinner, inner)
		placed := lipgloss.Place(width, contentHeight, lipgloss.Center, lipgloss.Center, modalStr)
		return lipgloss.JoinVertical(lipgloss.Left, placed, legend)
	}

	// Fixed sections (each exactly 1 terminal line)
	projectBar := m.renderProjectBar(width)
	legend := m.renderLegend(width)

	fixedLines := 2 // projectBar + legend
	if m.focus == focusDetail {
		fixedLines++ // tab bar
	}

	contentHeight := height - fixedLines
	if contentHeight < 0 {
		contentHeight = 0
	}

	var body string
	if m.focus == focusDetail {
		tabBar := m.renderTabBar(width)
		tabContent := lipgloss.NewStyle().Height(contentHeight).Render(m.renderTabContent(contentHeight))
		body = lipgloss.JoinVertical(lipgloss.Left, tabBar, tabContent)
	} else {
		body = lipgloss.NewStyle().Height(contentHeight).Render(m.renderProjectList(width))
	}

	return lipgloss.JoinVertical(lipgloss.Left, projectBar, body, legend)
}

func (m projectsModel) headerText() string {
	if len(m.projects) > 0 {
		return fmt.Sprintf("  DAVE  (%d projects)", len(m.projects))
	}
	return "  DAVE"
}

func (m projectsModel) renderProjectBar(width int) string {
	var content string
	if m.focus == focusSearch || m.selectedProject == nil {
		content = styleInfo.Render("Search: ") + m.input.View()
	} else {
		name := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Render(m.selectedProject.ServiceName)
		content = styleInfo.Render("Project: ") + name + styleInfo.Render("  — F to search")
	}
	// Pad to full width with a bottom border line
	return lipgloss.NewStyle().
		Background(colorDark).
		Padding(0, 1).
		Width(width).
		Render(content)
}

func (m projectsModel) renderTabBar(width int) string {
	var parts []string
	for i, label := range tabLabels {
		if activeTab(i) == m.tab {
			if m.subFocus == subFocusTabBar {
				parts = append(parts, styleTabActive.Render(label))
			} else {
				// tab is active but focus is in content — same dark bg, slightly dimmed
				parts = append(parts, styleTabActive.Foreground(colorMuted).Render(label))
			}
		} else {
			parts = append(parts, styleTab.Render(label))
		}
	}
	sep := lipgloss.NewStyle().Background(colorTabBg).Render("  ")
	return styleTabBar.Width(width).Render(sep + strings.Join(parts, sep))
}

func (m projectsModel) renderTabContent(contentHeight int) string {
	if m.selectedProject == nil {
		return ""
	}
	p := m.selectedProject

	switch m.tab {
	case tabInfo:
		rows := []string{
			"",
			row("ID", p.ID),
			row("Service Name", p.ServiceName),
			row("Repository", p.Repository),
			row("Created", p.CreatedAt.Format("2006-01-02 15:04:05")),
			row("Updated", p.UpdatedAt.Format("2006-01-02 15:04:05")),
		}
		return strings.Join(rows, "\n")
	case tabReleases:
		return m.releases.view(m.width, contentHeight)
	case tabDeployments:
		return m.deployments.view(m.width, contentHeight)
	case tabMappings:
		return m.mappings.view(m.width, contentHeight)
	}
	return ""
}

func row(label, value string) string {
	return fmt.Sprintf("  %s  %s",
		styleInfo.Render(fmt.Sprintf("%-16s", label+":")),
		lipgloss.NewStyle().Foreground(colorWhite).Render(value),
	)
}

func (m projectsModel) renderProjectList(width int) string {
	if m.loading {
		return fmt.Sprintf("\n  %s Fetching projects...", m.spinner.View())
	}
	if m.err != nil {
		return "\n" + styleError.Render(fmt.Sprintf("  Error: %v", m.err))
	}
	if len(m.filtered) == 0 {
		return styleInfo.Render("\n  No projects found.")
	}

	rows := m.listHeight()
	showScroll := len(m.filtered) > rows
	if showScroll {
		rows-- // reserve one line for the scroll indicator
	}
	end := m.offset + rows
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	lines := make([]string, 0, rows+1)
	for i := m.offset; i < end; i++ {
		p := m.filtered[i]
		line := fmt.Sprintf("%-30s  %s", p.ID, p.Repository)
		if i == m.cursor {
			lines = append(lines, styleSelectedRow.Width(width).Render(line))
		} else {
			lines = append(lines, styleRow.Width(width).Render(line))
		}
	}
	if showScroll {
		lines = append(lines, styleDimRow.Render(fmt.Sprintf("  %d-%d / %d", m.offset+1, end, len(m.filtered))))
	}
	return strings.Join(lines, "\n")
}

func (m projectsModel) renderLegend(width int) string {
	var text string
	switch {
	case m.focus == focusSearch:
		text = "  enter select   ctrl+n new   ctrl+d delete   esc back   ctrl+c quit"
	case m.focus == focusDetail && m.tab == tabMappings:
		text = "  I R D M switch tab   ctrl+n new   ctrl+d delete   F search   ctrl+c quit"
	case m.focus == focusDetail:
		text = "  I R D M switch tab   F search   ctrl+c quit"
	}
	return styleStatusBar.Width(width).Render(text)
}

func loadProjectsCmd(client *api.Client) tea.Cmd {
	return func() tea.Msg {
		projects, err := client.ListProjects()
		return projectsLoadedMsg{projects: projects, err: err}
	}
}
