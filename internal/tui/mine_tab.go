package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

// mineLoadedMsg carries the session and the deployment mappings of every
// environment. Filtering happens at render time so the checkbox needs no reload.
type mineLoadedMsg struct {
	session *api.SessionInfo
	result  *api.AllMappingsResult
	err     error
}

// mineBranchesLoadedMsg carries the active branches of the project whose
// mapping is being edited, for the branch autocomplete.
type mineBranchesLoadedMsg struct {
	projectID string
	branches  []string
	err       error
}

// mineModel is the root "[Y] My mappings" tab: the deployment mappings the
// logged-in user last changed, across all environments.
type mineModel struct {
	client  *api.Client
	spinner spinner.Model

	loading bool
	loaded  bool
	err     error

	session    *api.SessionInfo
	mappings   []api.DeploymentMapping
	failedEnvs []string // environments whose mapping call failed on the last load
	totalEnvs  int

	hasAdminRole bool // synced from session; needed to edit protected envs

	includeRelease bool // checkbox at cursor 0; default off, so release is ignored
	cursor         int  // 0 = checkbox, 1.. = list rows
	notice         string

	// Edit and revert actions. The mappings tab's edit modal and its update
	// workflow are reused: a throwaway mappingsModel hosts the modal while
	// edit.editModal != nil.
	edit        mappingsModel
	editProject string
}

func newMineModel(client *api.Client) mineModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	return mineModel{client: client, spinner: s}
}

func (m mineModel) loadCmd() tea.Cmd {
	client := m.client
	return tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			session, err := client.GetSession()
			if err != nil {
				return mineLoadedMsg{err: err}
			}
			result, err := client.ListAllDeploymentMappings()
			return mineLoadedMsg{session: session, result: result, err: err}
		},
	)
}

func (m mineModel) ensureLoaded() (mineModel, tea.Cmd) {
	if m.loaded || m.loading {
		return m, nil
	}
	m.loading = true
	m.err = nil
	return m, m.loadCmd()
}

func (m mineModel) reload() (mineModel, tea.Cmd) {
	m.loaded = false
	m.loading = false
	m.cursor = 0
	m.notice = ""
	return m.ensureLoaded()
}

func (m mineModel) filtered() []api.DeploymentMapping {
	var ignore []string
	if !m.includeRelease {
		ignore = api.DefaultIgnoredBranches
	}
	return api.FilterMappings(m.mappings, m.session, ignore)
}

// editActive reports whether the edit modal is open.
func (m mineModel) editActive() bool {
	return m.edit.editModal != nil
}

// isTextInputActive blocks the global tab shortcuts while the edit modal is open.
func (m mineModel) isTextInputActive() bool {
	return m.editActive()
}

// update handles messages. The third return value is true when the user
// wants to go back to the root tab bar.
func (m mineModel) update(msg tea.Msg) (mineModel, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case mineLoadedMsg:
		m.loading = false
		if cmd := unauthorizedRetryCmd(msg.err, m.loadCmd()); cmd != nil {
			return m, cmd, false
		}
		if msg.err != nil {
			m.err = msg.err
			return m, showErrCmd(msg.err), false
		}
		m.loaded = true
		m.session = msg.session
		m.mappings = msg.result.Mappings
		m.failedEnvs = msg.result.FailedEnvIDs()
		m.totalEnvs = msg.result.TotalEnvs
		return m, nil, false

	case mineBranchesLoadedMsg:
		// Autocomplete is optional, so errors are ignored.
		if msg.err == nil && m.editActive() && m.editProject == msg.projectID {
			m.edit.editModal.branchSuggestions = msg.branches
			m.edit.knownBranches = msg.branches
		}
		return m, nil, false

	case spinner.TickMsg:
		var cmd tea.Cmd
		if m.loading {
			m.spinner, cmd = m.spinner.Update(msg)
		}
		if m.editActive() {
			var ecmd tea.Cmd
			m.edit, ecmd, _ = m.edit.update(m.editProject, msg)
			cmd = tea.Batch(cmd, ecmd)
		}
		return m, cmd, false

	case tea.KeyMsg:
		if m.editActive() {
			return m.forwardToEdit(msg)
		}
		return m.updateKey(msg)
	}

	// Other async messages (mapping updated, releases checked, ...) belong to
	// the edit workflow.
	if m.editActive() {
		return m.forwardToEdit(msg)
	}
	return m, nil, false
}

// forwardToEdit passes a message to the hosted mappings model and reloads
// the list once the modal closes after a successful update.
func (m mineModel) forwardToEdit(msg tea.Msg) (mineModel, tea.Cmd, bool) {
	didUpdate := m.edit.editModal.didUpdate
	var cmd tea.Cmd
	m.edit, cmd, _ = m.edit.update(m.editProject, msg)
	if m.edit.editModal == nil {
		// The mappings model asks to reload its own project list on close.
		// Replace that with a reload of this tab.
		m.edit = newMappingsModel(m.client)
		m.editProject = ""
		if didUpdate {
			var reload tea.Cmd
			m, reload = m.reload()
			return m, reload, false
		}
		return m, nil, false
	}
	return m, cmd, false
}

func (m mineModel) updateKey(msg tea.KeyMsg) (mineModel, tea.Cmd, bool) {
	rows := len(m.filtered())
	m.notice = ""
	switch msg.String() {
	case "up":
		if m.cursor == 0 {
			return m, nil, true
		}
		m.cursor--
	case "down":
		if m.cursor < rows {
			m.cursor++
		}
	case " ":
		if m.cursor == 0 {
			m.includeRelease = !m.includeRelease
		}
	case "enter":
		if m.cursor == 0 {
			m.includeRelease = !m.includeRelease
		} else if m.cursor <= rows {
			return m.openEdit(m.filtered()[m.cursor-1])
		}
	case "r":
		if m.cursor > 0 && m.cursor <= rows {
			return m.startRevert(m.filtered()[m.cursor-1])
		}
	case "ctrl+r":
		var cmd tea.Cmd
		m, cmd = m.reload()
		return m, cmd, false
	}
	if m.cursor > rows {
		m.cursor = rows
	}
	return m, nil, false
}

// openEdit opens the mappings edit modal for dm, as the Projects tab does on
// enter, and loads the project's active branches for the autocomplete.
func (m mineModel) openEdit(dm api.DeploymentMapping) (mineModel, tea.Cmd, bool) {
	m.edit = newMappingsModel(m.client)
	m.edit.hasAdminRole = m.hasAdminRole
	m.edit.editModal = newEditMappingModal(dm)
	if isProtectedEnv(dm.EnvironmentID) && !m.hasAdminRole {
		m.edit.editModal.focused = editFieldUpdate
	}
	m.editProject = dm.ProjectID
	client := m.client
	projectID := dm.ProjectID
	return m, func() tea.Msg {
		branches, err := client.ListActiveBranches(projectID)
		return mineBranchesLoadedMsg{projectID: projectID, branches: branches, err: err}
	}, false
}

// startRevert opens the mappings edit modal for dm with the branch preset to
// "release" and fires its update workflow at once.
func (m mineModel) startRevert(dm api.DeploymentMapping) (mineModel, tea.Cmd, bool) {
	if dm.Branch == api.DefaultIgnoredBranches[0] {
		m.notice = "Mapping is already on 'release'"
		return m, nil, false
	}
	if isProtectedEnv(dm.EnvironmentID) && !m.hasAdminRole {
		m.notice = fmt.Sprintf("Environment %q is protected; admin role required", dm.EnvironmentID)
		return m, nil, false
	}
	m.edit = newMappingsModel(m.client)
	m.edit.hasAdminRole = m.hasAdminRole
	m.edit.editModal = newEditMappingModal(dm)
	m.edit.editModal.branch = api.DefaultIgnoredBranches[0]
	m.edit.editModal.branchPos = len(m.edit.editModal.branch)
	m.edit.editModal.focused = editFieldUpdate
	m.editProject = dm.ProjectID
	// Press the Update button on the user's behalf.
	var cmd tea.Cmd
	m.edit, cmd, _ = m.edit.update(m.editProject, tea.KeyMsg{Type: tea.KeyEnter})
	return m, cmd, false
}

const (
	wMineProject = 28
	wMineEnv     = 16
	wMineBranch  = 30
	wMineAuto    = 6
)

func mineHeader() string {
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %-*s  %s",
		wMineProject, "PROJECT",
		wMineEnv, "ENVIRONMENT",
		wMineBranch, "BRANCH",
		wMineAuto, "AUTO",
		"UPDATED AT",
	)
}

func mineRow(dm api.DeploymentMapping) string {
	auto := "no"
	if dm.AutoDeploy {
		auto = "yes"
	}
	updAt := ""
	if !dm.UpdatedAt.IsZero() {
		updAt = dm.UpdatedAt.Format("2006-01-02 15:04")
	}
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %-*s  %s",
		wMineProject, truncate(dm.ProjectID, wMineProject),
		wMineEnv, truncate(dm.EnvironmentID, wMineEnv),
		wMineBranch, truncate(dm.Branch, wMineBranch),
		wMineAuto, auto,
		updAt,
	)
}

func (m mineModel) legendText() string {
	if m.editActive() {
		if m.edit.editModal.workflowPhase != workflowPhaseIdle {
			return "  ←→ choose   enter confirm   esc close"
		}
		return "  tab next field   → branch suggestions   space toggle auto-deploy   enter update   esc close"
	}
	return "  ↑↓ navigate   enter edit   r revert to release   space toggle checkbox   ctrl+r reload   ctrl+c quit"
}

// view renders the tab. focused tells whether the sub-model has keyboard focus.
func (m mineModel) view(width, height int, focused bool) string {
	legend := styleStatusBar.Width(width).Render(m.legendText())
	contentHeight := height - 1
	if contentHeight < 1 {
		contentHeight = 1
	}

	s := newPaneStyles(width)
	lines := make([]string, contentHeight)
	for i := range lines {
		lines[i] = s.empty
	}

	row := 0
	title := " My mappings"
	if m.session != nil {
		who := m.session.FullName
		if who == "" {
			who = m.session.Email
		}
		if who != "" {
			title += "  " + fgMuted + "(" + who + ")" + fgReset
		}
	}
	lines[row] = s.title.Render(title)
	row++

	if row < contentHeight {
		checkMark := "[ ]"
		if m.includeRelease {
			checkMark = "[x]"
		}
		checkboxText := fmt.Sprintf(" %s include 'release'", checkMark)
		if m.cursor == 0 && focused {
			lines[row] = s.selected.Render(checkboxText)
		} else {
			lines[row] = s.normal.Render(checkboxText)
		}
		row++
	}

	switch {
	case row >= contentHeight:
	case m.loading:
		lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading mappings from all environments...", m.spinner.View()))
	case m.err != nil:
		lines[row] = styleError.Width(width).Render(fmt.Sprintf(" %v", m.err))
	case !m.loaded:
	default:
		m.buildListLines(lines, s, width, row, contentHeight, focused)
	}

	if m.editActive() {
		overlayModal(lines, m.edit.renderEditModal(width), contentHeight)
	}

	content := strings.Join(lines, "\n")
	return lipgloss.JoinVertical(lipgloss.Left, content, legend)
}

func (m mineModel) buildListLines(lines []string, s paneStyles, width, row, height int, focused bool) {
	if len(m.failedEnvs) > 0 && row < height {
		warn := fmt.Sprintf(" ⚠️  %d of %d environments failed to load: %s",
			len(m.failedEnvs), m.totalEnvs, strings.Join(m.failedEnvs, ", "))
		lines[row] = lipgloss.NewStyle().Foreground(colorYellow).Width(width).MaxHeight(1).Render(warn)
		row++
	}
	if m.notice != "" && row < height {
		lines[row] = lipgloss.NewStyle().Foreground(colorYellow).Width(width).Render(" " + m.notice)
		row++
	}
	if row >= height {
		return
	}

	filtered := m.filtered()
	if len(filtered) == 0 {
		if m.includeRelease {
			lines[row] = s.muted.Render(" No mappings updated by you")
		} else {
			lines[row] = s.muted.Render(" No mappings updated by you outside 'release'")
		}
		return
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(width)
	lines[row] = headerStyle.Render(mineHeader())
	row++

	contentRows := height - row
	showScroll := len(filtered) > contentRows
	if showScroll {
		contentRows--
	}
	if contentRows < 1 {
		contentRows = 1
	}

	// Keep the selected row visible; the offset is derived from the cursor.
	listCursor := m.cursor - 1
	if listCursor < 0 {
		listCursor = 0
	}
	offset := 0
	if listCursor >= contentRows {
		offset = listCursor - contentRows + 1
	}

	end := offset + contentRows
	if end > len(filtered) {
		end = len(filtered)
	}

	for i := offset; i < end && row < height; i++ {
		line := mineRow(filtered[i])
		if m.cursor == i+1 && focused {
			lines[row] = s.selected.Render(line)
		} else {
			lines[row] = s.normal.Render(line)
		}
		row++
	}

	if showScroll && row < height {
		lines[row] = s.muted.Render(fmt.Sprintf("  %d-%d / %d", offset+1, end, len(filtered)))
	}
}
