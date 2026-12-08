package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

// ── Protected environments (read-only) ───────────────────────────────────────

func isProtectedEnv(envID string) bool {
	return envID == "prod" || envID == "test-demo"
}

// ── Edit-modal field focus constants ─────────────────────────────────────────

const (
	editFieldBranch = iota
	editFieldAutoDeploy
	editFieldUpdate
)

// ── Update workflow types ─────────────────────────────────────────────────────

type updateWorkflowPhase int

const (
	workflowPhaseIdle updateWorkflowPhase = iota
	workflowPhaseUpdating
	workflowPhaseCheckingReleases
	workflowPhaseFetchingRelease
	workflowPhaseAwaitingChoice
	workflowPhaseDeploying
	workflowPhaseBuilding
	workflowPhaseDone
	workflowPhaseError
)

type workflowLogEntry struct {
	icon     string // emoji or symbol; empty for indent-only lines
	text     string
	spinning bool // if true, render with the shared spinner
}

type workflowAction int

const (
	actionDeployRelease workflowAction = iota
	actionCreateAndDeploy
	actionTriggerBuild
	actionCancel
	actionClose
)

type workflowButton struct {
	label    string
	action   workflowAction
	disabled bool // true once the user has made a choice
}

// ── Edit mapping modal ────────────────────────────────────────────────────────

type editMappingModal struct {
	mapping    api.DeploymentMapping
	branch     string
	branchPos  int
	autoDeploy bool
	focused    int
	err        error

	// Branch autocomplete
	branchSuggestions    []string // active branches (provided at open time)
	branchDropdown       bool     // whether suggestion dropdown is visible
	branchDropdownCursor int
	branchDropdownOffset int

	// Workflow state (active when workflowPhase != workflowPhaseIdle)
	workflowPhase     updateWorkflowPhase
	workflowLog       []workflowLogEntry
	workflowButtons   []workflowButton
	workflowBtnCursor int
	workflowRelease   *api.Release
	workflowInfo      *api.ReleaseInfo
	didUpdate         bool // true once the PUT succeeded — triggers list reload on close

}

const maxBranchDropdownItems = 6

func newEditMappingModal(dm api.DeploymentMapping) *editMappingModal {
	return &editMappingModal{
		mapping:    dm,
		branch:     dm.Branch,
		branchPos:  len(dm.Branch),
		autoDeploy: dm.AutoDeploy,
		focused:    editFieldBranch,
	}
}

// ── Delete-confirm modal ─────────────────────────────────────────────────────

const (
	deleteConfirmFieldInput = iota
	deleteConfirmFieldButton
)

type deleteConfirmModal struct {
	mappingID string // mapping to delete
	targetEnv string // must match exactly to enable deletion
	input     string
	inputPos  int
	focused   int
	loading   bool
}

// ── Create-modal field focus constants ───────────────────────────────────────

const (
	createFieldEnv = iota
	createFieldBranch
	createFieldAutoDeploy
	createFieldButton

	maxEnvDropdownItems = 5
)

// ── Create mapping modal ─────────────────────────────────────────────────────

type createMappingModal struct {
	// Env combobox
	envFilter     string
	envAll        []string // available environments (already-mapped ones excluded)
	envCursor     int
	envListOffset int
	envDropdown   bool
	envSelected   string
	envsLoading   bool
	envsErr       error

	// Branch text field + autocomplete
	branch               string
	branchPos            int // caret position within branch
	branchDropdown       bool
	branchDropdownCursor int
	branchDropdownOffset int
	branchSuggestions    []string

	// Auto Deploy toggle
	autoDeploy bool

	// Focus
	focused int

	// Submit state
	loading bool
	err     error
}

func (m *createMappingModal) filteredEnvs() []string {
	if m.envFilter == "" {
		return m.envAll
	}
	q := strings.ToLower(m.envFilter)
	var out []string
	for _, e := range m.envAll {
		if strings.Contains(strings.ToLower(e), q) {
			out = append(out, e)
		}
	}
	return out
}

// ── Message types ─────────────────────────────────────────────────────────────

type mappingsLoadedMsg struct {
	mappings []api.DeploymentMapping
	err      error
}

type createModalEnvsLoadedMsg struct {
	envs []string
	err  error
}

type mappingCreatedMsg struct {
	err error
}

type mappingDeletedMsg struct {
	err error
}

type mappingUpdatedMsg struct{ err error }

type releasesCheckedMsg struct {
	releases []api.Release
	err      error
}

type releaseInfoFetchedMsg struct {
	info *api.ReleaseInfo
	err  error
}

type deploymentCreatedMsg struct{ err error }
type buildDispatchedMsg struct{ err error }

// ── Model ─────────────────────────────────────────────────────────────────────

type mappingsModel struct {
	client        *api.Client
	mappings      []api.DeploymentMapping
	cursor        int
	offset        int
	loading       bool
	err           error
	spinner       spinner.Model
	createModal   *createMappingModal
	editModal     *editMappingModal
	deleteModal   *deleteConfirmModal
	knownBranches []string // synced from releases model
	projectRepo   string   // synced from projects model
	hasAdminRole  bool     // synced from session; controls editing of protected envs
}

// isInputActive returns true when a text input field has keyboard focus,
// so the caller can suppress global shortcut keys.
func (m mappingsModel) isInputActive() bool {
	// deleteModal takes priority — it overlays the edit modal which stays open.
	if m.deleteModal != nil {
		return m.deleteModal.focused == deleteConfirmFieldInput
	}
	if m.createModal != nil {
		f := m.createModal.focused
		return f == createFieldEnv || f == createFieldBranch
	}
	if m.editModal != nil {
		if m.editModal.workflowPhase != workflowPhaseIdle {
			return false
		}
		locked := isProtectedEnv(m.editModal.mapping.EnvironmentID) && !m.hasAdminRole
		return m.editModal.focused == editFieldBranch && !locked
	}
	return false
}

// editModalIsSpinning reports whether the edit modal workflow is awaiting an API response.
func (m mappingsModel) editModalIsSpinning() bool {
	if m.editModal == nil {
		return false
	}
	p := m.editModal.workflowPhase
	return p == workflowPhaseUpdating || p == workflowPhaseCheckingReleases ||
		p == workflowPhaseFetchingRelease || p == workflowPhaseDeploying || p == workflowPhaseBuilding
}

func (m mappingsModel) isSpinning() bool {
	return m.loading || m.editModalIsSpinning()
}

func newMappingsModel(client *api.Client) mappingsModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	return mappingsModel{client: client, spinner: s}
}

func (m *mappingsModel) load(projectID string) tea.Cmd {
	m.loading = true
	return tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			mappings, err := m.client.ListDeploymentMappings(projectID)
			return mappingsLoadedMsg{mappings: mappings, err: err}
		},
	)
}

// update returns (model, cmd, backToTabBar).
func (m mappingsModel) update(projectID string, msg tea.Msg) (mappingsModel, tea.Cmd, bool) {
	// Handle async messages regardless of modal state.
	switch msg := msg.(type) {
	case mappingsLoadedMsg:
		m.loading = false
		if cmd := unauthorizedCmd(msg.err); cmd != nil {
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		m.mappings = msg.mappings
		m.cursor = 0
		m.offset = 0
		return m, nil, false

	case createModalEnvsLoadedMsg:
		if m.createModal != nil {
			m.createModal.envsLoading = false
			if msg.err != nil {
				return m, showErrCmd(msg.err), false
			}
			m.createModal.envAll = msg.envs
		}
		return m, nil, false

	case mappingCreatedMsg:
		if m.createModal != nil {
			m.createModal.loading = false
			if msg.err != nil {
				return m, showErrCmd(msg.err), false
			} else {
				m.createModal = nil
				return m, m.load(projectID), false
			}
		}
		return m, nil, false

	case mappingDeletedMsg:
		if m.deleteModal != nil {
			m.deleteModal.loading = false
			if msg.err != nil {
				return m, showErrCmd(msg.err), false
			}
			m.deleteModal = nil
			m.editModal = nil
			return m, m.load(projectID), false
		}
		return m, nil, false

	case mappingUpdatedMsg:
		if m.editModal == nil || m.editModal.workflowPhase != workflowPhaseUpdating {
			return m, nil, false
		}
		if msg.err != nil {
			m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "❌", "Failed to update mapping: "+msg.err.Error())
			m.editModal.workflowPhase = workflowPhaseError
			m.editModal.workflowButtons = []workflowButton{{label: "Close", action: actionClose}}
			return m, nil, false
		}
		m.editModal.didUpdate = true
		m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "✅", "Deployment mapping updated!")
		m.editModal.workflowPhase = workflowPhaseCheckingReleases
		m.editModal.workflowLog = append(m.editModal.workflowLog, workflowLogEntry{spinning: true, text: "Checking for existing releases..."})
		branch := m.editModal.branch
		return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
			releases, err := m.client.ListReleases(projectID, branch, 1)
			return releasesCheckedMsg{releases: releases, err: err}
		}), false

	case releasesCheckedMsg:
		if m.editModal == nil || m.editModal.workflowPhase != workflowPhaseCheckingReleases {
			return m, nil, false
		}
		if msg.err != nil {
			m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "❌", "Failed to check releases: "+msg.err.Error())
			m.editModal.workflowPhase = workflowPhaseError
			m.editModal.workflowButtons = []workflowButton{{label: "Close", action: actionClose}}
			return m, nil, false
		}
		if len(msg.releases) == 0 {
			m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "🤔", "No release found for branch '"+m.editModal.branch+"'.")
			note := "A build will create a release."
			if m.editModal.autoDeploy {
				note = "A build will create a release, then auto-deploy it (autoDeploy is on)."
			}
			m.editModal.workflowLog = append(m.editModal.workflowLog, workflowLogEntry{text: "   " + note})
			m.editModal.workflowPhase = workflowPhaseAwaitingChoice
			m.editModal.workflowButtons = []workflowButton{
				{label: "Yes, trigger build", action: actionTriggerBuild},
				{label: "Cancel", action: actionCancel},
			}
			m.editModal.workflowBtnCursor = 0
			return m, nil, false
		}
		release := msg.releases[0]
		m.editModal.workflowRelease = &release
		m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "🔍", "Found a release for '"+m.editModal.branch+"', fetching details...")
		m.editModal.workflowPhase = workflowPhaseFetchingRelease
		m.editModal.workflowLog = append(m.editModal.workflowLog, workflowLogEntry{spinning: true, text: "Fetching release info..."})
		releaseID := release.ID
		return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
			info, err := m.client.GetReleaseInfo("NULL", releaseID)
			return releaseInfoFetchedMsg{info: info, err: err}
		}), false

	case releaseInfoFetchedMsg:
		if m.editModal == nil || m.editModal.workflowPhase != workflowPhaseFetchingRelease {
			return m, nil, false
		}
		if msg.err != nil {
			m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "❌", "Failed to fetch release info: "+msg.err.Error())
			m.editModal.workflowPhase = workflowPhaseError
			m.editModal.workflowButtons = []workflowButton{{label: "Close", action: actionClose}}
			return m, nil, false
		}
		m.editModal.workflowInfo = msg.info
		// Remove the "Fetching release info..." spinner — the detail lines below are sufficient.
		for i := len(m.editModal.workflowLog) - 1; i >= 0; i-- {
			if m.editModal.workflowLog[i].spinning {
				m.editModal.workflowLog = append(m.editModal.workflowLog[:i], m.editModal.workflowLog[i+1:]...)
				break
			}
		}
		date := msg.info.Commit.Author.Date
		if len(date) > 10 {
			date = date[:10]
		}
		m.editModal.workflowLog = append(m.editModal.workflowLog,
			workflowLogEntry{text: "   date:    " + date},
			workflowLogEntry{text: "   author:  " + msg.info.Commit.Author.Name},
			workflowLogEntry{text: "   msg:     " + truncate(msg.info.Commit.Message, 50)},
		)
		if msg.info.IsHeadCommit {
			m.editModal.workflowPhase = workflowPhaseAwaitingChoice
			m.editModal.workflowButtons = []workflowButton{
				{label: "🚀 Deploy this release", action: actionDeployRelease},
			}
		} else {
			m.editModal.workflowLog = append(m.editModal.workflowLog,
				workflowLogEntry{icon: "⚠️", text: "Newer commits found for this branch!"},
			)
			m.editModal.workflowPhase = workflowPhaseAwaitingChoice
			m.editModal.workflowButtons = []workflowButton{
				{label: "🚀 Deploy this release", action: actionDeployRelease},
				{label: "🔨 Create new release and deploy", action: actionCreateAndDeploy},
			}
		}
		m.editModal.workflowBtnCursor = 0
		return m, nil, false

	case deploymentCreatedMsg:
		if m.editModal == nil || m.editModal.workflowPhase != workflowPhaseDeploying {
			return m, nil, false
		}
		if msg.err != nil {
			m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "❌", "Failed to create deployment: "+msg.err.Error())
			m.editModal.workflowPhase = workflowPhaseError
			m.editModal.workflowButtons = []workflowButton{{label: "Close", action: actionClose}}
			return m, nil, false
		}
		m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "✅", "Deployment created successfully! 🎉")
		m.editModal.workflowPhase = workflowPhaseDone
		m.editModal.workflowButtons = []workflowButton{{label: "✨ Close", action: actionClose}}
		m.editModal.workflowBtnCursor = 0
		return m, nil, false

	case buildDispatchedMsg:
		if m.editModal == nil || m.editModal.workflowPhase != workflowPhaseBuilding {
			return m, nil, false
		}
		if msg.err != nil {
			m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "❌", "Failed to trigger build: "+msg.err.Error())
			m.editModal.workflowPhase = workflowPhaseError
			m.editModal.workflowButtons = []workflowButton{{label: "Close", action: actionClose}}
			return m, nil, false
		}
		buildMsg := "Build triggered!"
		if m.editModal.autoDeploy {
			buildMsg = "Build triggered! Will auto-deploy when complete. 🎉"
		}
		m.editModal.workflowLog = replaceLastSpinner(m.editModal.workflowLog, "🔨", buildMsg)
		m.editModal.workflowPhase = workflowPhaseDone
		m.editModal.workflowButtons = []workflowButton{{label: "✨ Close", action: actionClose}}
		m.editModal.workflowBtnCursor = 0
		return m, nil, false

	case spinner.TickMsg:
		if m.loading || m.editModalIsSpinning() {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd, false
		}
	}

	// If delete confirm modal is open, route all key events to it.
	if m.deleteModal != nil {
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			return m.handleDeleteModalKey(projectID, keyMsg)
		}
		return m, nil, false
	}

	// If edit modal is open, route all key events to it.
	if m.editModal != nil {
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			return m.handleEditModalKey(projectID, keyMsg)
		}
		return m, nil, false
	}

	// If create modal is open, route all key events to it.
	if m.createModal != nil {
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			return m.handleCreateModalKey(projectID, keyMsg)
		}
		return m, nil, false
	}

	// Normal list key handling.
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "up":
			if m.cursor == 0 {
				return m, nil, true // back to tab bar
			}
			m.cursor--
			if m.cursor < m.offset {
				m.offset--
			}
		case "down":
			if m.cursor < len(m.mappings)-1 {
				m.cursor++
			}
		case "enter":
			if m.cursor < len(m.mappings) {
				dm := m.mappings[m.cursor]
				m.editModal = newEditMappingModal(dm)
				m.editModal.branchSuggestions = m.knownBranches
				if isProtectedEnv(dm.EnvironmentID) && !m.hasAdminRole {
					m.editModal.focused = editFieldUpdate
				}
			}
		case "ctrl+d":
			if m.cursor < len(m.mappings) {
				dm := m.mappings[m.cursor]
				m.deleteModal = &deleteConfirmModal{mappingID: dm.ID, targetEnv: dm.EnvironmentID}
			}
		case "ctrl+n":
			if projectID != "" {
				m.createModal = &createMappingModal{envsLoading: true, autoDeploy: true, branchSuggestions: m.knownBranches}
				alreadyMapped := make(map[string]bool)
				for _, dm := range m.mappings {
					if !dm.IsInterpolated {
						alreadyMapped[dm.EnvironmentID] = true
					}
				}
				return m, func() tea.Msg {
					envs, err := m.client.ListEnvironments()
					if err != nil {
						return createModalEnvsLoadedMsg{err: err}
					}
					ids := make([]string, 0, len(envs))
					for _, e := range envs {
						if !alreadyMapped[e.ID] {
							ids = append(ids, e.ID)
						}
					}
					return createModalEnvsLoadedMsg{envs: sortEnvironments(ids)}
				}, false
			}
		}
	}

	return m, nil, false
}

func (m *createMappingModal) filteredBranchSuggestions() []string {
	if m.branch == "" {
		return m.branchSuggestions
	}
	q := strings.ToLower(m.branch)
	var out []string
	for _, b := range m.branchSuggestions {
		if strings.Contains(strings.ToLower(b), q) {
			out = append(out, b)
		}
	}
	return out
}

func (m *editMappingModal) filteredBranchSuggestions() []string {
	if m.branch == "" {
		return m.branchSuggestions
	}
	q := strings.ToLower(m.branch)
	var out []string
	for _, b := range m.branchSuggestions {
		if strings.Contains(strings.ToLower(b), q) {
			out = append(out, b)
		}
	}
	return out
}

// handleEditModalKey processes key events for the edit/delete modal.
func (m mappingsModel) handleEditModalKey(projectID string, msg tea.KeyMsg) (mappingsModel, tea.Cmd, bool) {
	modal := m.editModal
	key := msg.String()
	locked := isProtectedEnv(modal.mapping.EnvironmentID) && !m.hasAdminRole

	if key == "esc" {
		var cmd tea.Cmd
		m, cmd = m.closeEditModal(projectID)
		return m, cmd, false
	}

	// Delegate to workflow handler once the workflow has started.
	if modal.workflowPhase != workflowPhaseIdle {
		return m.handleWorkflowKey(projectID, msg)
	}

	// While checking permissions or when user is not an admin, only the
	// Update button is navigable (disabled).
	if locked {
		return m, nil, false
	}

	switch modal.focused {
	case editFieldBranch:
		if modal.branchDropdown {
			// Dropdown navigation mode — typing still updates the text and filters.
			filtered := modal.filteredBranchSuggestions()
			switch key {
			case "esc", "left":
				modal.branchDropdown = false
			case "up":
				if modal.branchDropdownCursor > 0 {
					modal.branchDropdownCursor--
					if modal.branchDropdownCursor < modal.branchDropdownOffset {
						modal.branchDropdownOffset--
					}
				} else {
					modal.branchDropdown = false
				}
			case "down":
				if modal.branchDropdownCursor < len(filtered)-1 {
					modal.branchDropdownCursor++
					if modal.branchDropdownCursor >= modal.branchDropdownOffset+maxBranchDropdownItems {
						modal.branchDropdownOffset++
					}
				}
			case "enter", "right":
				if modal.branchDropdownCursor < len(filtered) {
					modal.branch = filtered[modal.branchDropdownCursor]
					modal.branchPos = len(modal.branch)
				}
				modal.branchDropdown = false
			case "tab":
				modal.branchDropdown = false
				modal.focused = editFieldAutoDeploy
			case "backspace":
				if modal.branchPos > 0 {
					modal.branch = modal.branch[:modal.branchPos-1] + modal.branch[modal.branchPos:]
					modal.branchPos--
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			default:
				if len(msg.Runes) > 0 {
					r := string(msg.Runes)
					modal.branch = modal.branch[:modal.branchPos] + r + modal.branch[modal.branchPos:]
					modal.branchPos += len(r)
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			}
		} else {
			// Text input mode.
			switch key {
			case "tab":
				modal.focused = editFieldAutoDeploy
			case "down", "enter":
				modal.focused = editFieldAutoDeploy
			case "shift+tab", "up":
				modal.focused = editFieldUpdate
			case "left":
				if modal.branchPos > 0 {
					modal.branchPos--
				}
			case "right":
				filtered := modal.filteredBranchSuggestions()
				if modal.branchPos == len(modal.branch) && len(filtered) > 0 {
					modal.branchDropdown = true
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
				} else if modal.branchPos < len(modal.branch) {
					modal.branchPos++
				}
			case "home", "ctrl+a":
				modal.branchPos = 0
			case "end", "ctrl+e":
				modal.branchPos = len(modal.branch)
			case "backspace":
				if modal.branchPos > 0 {
					modal.branch = modal.branch[:modal.branchPos-1] + modal.branch[modal.branchPos:]
					modal.branchPos--
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			default:
				if len(msg.Runes) > 0 {
					r := string(msg.Runes)
					modal.branch = modal.branch[:modal.branchPos] + r + modal.branch[modal.branchPos:]
					modal.branchPos += len(r)
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			}
		}

	case editFieldAutoDeploy:
		switch key {
		case " ":
			modal.autoDeploy = !modal.autoDeploy
		case "tab", "down", "enter":
			modal.focused = editFieldUpdate
		case "shift+tab", "up":
			modal.focused = editFieldBranch
		}

	case editFieldUpdate:
		switch key {
		case "enter", " ":
			if modal.branch == modal.mapping.Branch && modal.autoDeploy == modal.mapping.AutoDeploy {
				break
			}
			modal.workflowPhase = workflowPhaseUpdating
			modal.workflowLog = []workflowLogEntry{{spinning: true, text: "Updating deployment mapping..."}}
			branch := modal.branch
			auto := modal.autoDeploy
			mappingID := modal.mapping.ID
			return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
				err := m.client.UpdateDeploymentMapping(projectID, mappingID, api.UpdateMappingRequest{
					AutoDeploy: auto,
					Branch:     branch,
				})
				return mappingUpdatedMsg{err: err}
			}), false
		case "tab", "down", "right":
			modal.focused = editFieldBranch
		case "shift+tab", "up":
			modal.focused = editFieldAutoDeploy
		}
	}

	if key == "ctrl+d" && !locked {
		m.editModal = modal
		m.deleteModal = &deleteConfirmModal{mappingID: modal.mapping.ID, targetEnv: modal.mapping.EnvironmentID}
		return m, nil, false
	}

	return m, nil, false
}

// closeEditModal closes the edit modal, reloading the mappings list if an update was committed.
func (m mappingsModel) closeEditModal(projectID string) (mappingsModel, tea.Cmd) {
	reload := m.editModal != nil && m.editModal.didUpdate
	m.editModal = nil
	if reload {
		return m, m.load(projectID)
	}
	return m, nil
}

// handleWorkflowKey routes key events during an active update workflow.
func (m mappingsModel) handleWorkflowKey(projectID string, msg tea.KeyMsg) (mappingsModel, tea.Cmd, bool) {
	modal := m.editModal
	key := msg.String()

	interactive := modal.workflowPhase == workflowPhaseAwaitingChoice ||
		modal.workflowPhase == workflowPhaseDone ||
		modal.workflowPhase == workflowPhaseError
	if !interactive || len(modal.workflowButtons) == 0 {
		return m, nil, false
	}

	switch key {
	case "left", "up", "shift+tab":
		if modal.workflowBtnCursor > 0 {
			modal.workflowBtnCursor--
		}
	case "right", "down", "tab":
		if modal.workflowBtnCursor < len(modal.workflowButtons)-1 {
			modal.workflowBtnCursor++
		}
	case "enter", " ":
		btn := modal.workflowButtons[modal.workflowBtnCursor]
		if btn.disabled {
			return m, nil, false
		}
		for i := range modal.workflowButtons {
			modal.workflowButtons[i].disabled = true
		}
		return m.fireWorkflowAction(projectID, btn.action)
	}

	return m, nil, false
}

// fireWorkflowAction executes the selected workflow button action.
func (m mappingsModel) fireWorkflowAction(projectID string, action workflowAction) (mappingsModel, tea.Cmd, bool) {
	modal := m.editModal
	switch action {
	case actionClose, actionCancel:
		var cmd tea.Cmd
		m, cmd = m.closeEditModal(projectID)
		return m, cmd, false

	case actionDeployRelease:
		modal.workflowPhase = workflowPhaseDeploying
		modal.workflowLog = append(modal.workflowLog, workflowLogEntry{spinning: true, text: "Creating deployment..."})
		release := modal.workflowRelease
		envID := modal.mapping.EnvironmentID
		return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
			err := m.client.CreateDeployment(projectID, api.CreateDeploymentRequest{
				EnvironmentID: envID,
				ReleaseID:     release.ID,
			})
			return deploymentCreatedMsg{err: err}
		}), false

	case actionCreateAndDeploy, actionTriggerBuild:
		modal.workflowPhase = workflowPhaseBuilding
		modal.workflowLog = append(modal.workflowLog, workflowLogEntry{spinning: true, text: "Triggering build..."})
		branch := modal.branch
		return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
			err := m.client.DispatchBuild(projectID, api.DispatchBuildRequest{Ref: branch})
			return buildDispatchedMsg{err: err}
		}), false
	}

	return m, nil, false
}

// handleCreateModalKey processes key events for the create modal.
func (m mappingsModel) handleCreateModalKey(projectID string, msg tea.KeyMsg) (mappingsModel, tea.Cmd, bool) {
	modal := m.createModal
	key := msg.String()

	// Esc: close dropdown first, then close modal.
	if key == "esc" {
		if modal.envDropdown {
			modal.envDropdown = false
			modal.envFilter = ""
			return m, nil, false
		}
		m.createModal = nil
		return m, nil, false
	}

	switch modal.focused {

	case createFieldEnv:
		switch key {
		case "tab", "down":
			if modal.envDropdown {
				filtered := modal.filteredEnvs()
				if modal.envCursor < len(filtered)-1 {
					modal.envCursor++
					if modal.envCursor >= modal.envListOffset+maxEnvDropdownItems {
						modal.envListOffset++
					}
				}
			} else {
				modal.focused = createFieldBranch
			}
		case "up":
			if modal.envDropdown {
				if modal.envCursor > 0 {
					modal.envCursor--
					if modal.envCursor < modal.envListOffset {
						modal.envListOffset--
					}
				} else {
					// at top of list: close dropdown
					modal.envDropdown = false
					modal.envFilter = ""
				}
			}
			// at top field, don't wrap around
		case "shift+tab":
			modal.envDropdown = false
			modal.envFilter = ""
			// already first field, stay
		case "enter":
			if modal.envDropdown {
				filtered := modal.filteredEnvs()
				if modal.envCursor < len(filtered) {
					modal.envSelected = filtered[modal.envCursor]
				}
				modal.envDropdown = false
				modal.envFilter = ""
			} else {
				modal.envDropdown = true
				modal.envCursor = 0
				modal.envListOffset = 0
			}
		case "backspace":
			if modal.envDropdown {
				// Filter mode: erase last filter char; empty filter+backspace clears selection
				if len(modal.envFilter) > 0 {
					modal.envFilter = modal.envFilter[:len(modal.envFilter)-1]
					modal.envCursor = 0
					modal.envListOffset = 0
				} else {
					modal.envDropdown = false
				}
			} else if modal.envSelected != "" {
				// Selection display: backspace just reopens dropdown to re-select
				modal.envDropdown = true
				modal.envCursor = 0
				modal.envListOffset = 0
			}
		default:
			if len(msg.Runes) > 0 {
				modal.envFilter += string(msg.Runes)
				modal.envCursor = 0
				modal.envListOffset = 0
				modal.envDropdown = true
			}
		}

	case createFieldBranch:
		if modal.branchDropdown {
			filtered := modal.filteredBranchSuggestions()
			switch key {
			case "esc", "left":
				modal.branchDropdown = false
			case "up":
				if modal.branchDropdownCursor > 0 {
					modal.branchDropdownCursor--
					if modal.branchDropdownCursor < modal.branchDropdownOffset {
						modal.branchDropdownOffset--
					}
				} else {
					modal.branchDropdown = false
				}
			case "down":
				if modal.branchDropdownCursor < len(filtered)-1 {
					modal.branchDropdownCursor++
					if modal.branchDropdownCursor >= modal.branchDropdownOffset+maxBranchDropdownItems {
						modal.branchDropdownOffset++
					}
				}
			case "enter", "right":
				if modal.branchDropdownCursor < len(filtered) {
					modal.branch = filtered[modal.branchDropdownCursor]
					modal.branchPos = len(modal.branch)
				}
				modal.branchDropdown = false
			case "tab":
				modal.branchDropdown = false
				modal.focused = createFieldAutoDeploy
			case "backspace":
				if modal.branchPos > 0 {
					modal.branch = modal.branch[:modal.branchPos-1] + modal.branch[modal.branchPos:]
					modal.branchPos--
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			default:
				if len(msg.Runes) > 0 {
					r := string(msg.Runes)
					modal.branch = modal.branch[:modal.branchPos] + r + modal.branch[modal.branchPos:]
					modal.branchPos += len(r)
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			}
		} else {
			switch key {
			case "tab":
				modal.focused = createFieldAutoDeploy
			case "down", "enter":
				modal.focused = createFieldAutoDeploy
			case "shift+tab", "up":
				modal.focused = createFieldEnv
			case "left":
				if modal.branchPos > 0 {
					modal.branchPos--
				}
			case "right":
				filtered := modal.filteredBranchSuggestions()
				if modal.branchPos == len(modal.branch) && len(filtered) > 0 {
					modal.branchDropdown = true
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
				} else if modal.branchPos < len(modal.branch) {
					modal.branchPos++
				}
			case "home", "ctrl+a":
				modal.branchPos = 0
			case "end", "ctrl+e":
				modal.branchPos = len(modal.branch)
			case "backspace":
				if modal.branchPos > 0 {
					modal.branch = modal.branch[:modal.branchPos-1] + modal.branch[modal.branchPos:]
					modal.branchPos--
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			default:
				if len(msg.Runes) > 0 {
					r := string(msg.Runes)
					modal.branch = modal.branch[:modal.branchPos] + r + modal.branch[modal.branchPos:]
					modal.branchPos += len(r)
					modal.branchDropdownCursor = 0
					modal.branchDropdownOffset = 0
					modal.branchDropdown = len(modal.filteredBranchSuggestions()) > 0
				}
			}
		}

	case createFieldAutoDeploy:
		switch key {
		case " ":
			modal.autoDeploy = !modal.autoDeploy
		case "tab", "down", "enter":
			modal.focused = createFieldButton
		case "shift+tab", "up":
			modal.focused = createFieldBranch
		}

	case createFieldButton:
		switch key {
		case "enter", " ":
			if modal.envSelected == "" || modal.branch == "" {
				return m, nil, false // button is visually disabled; do nothing
			}
			modal.loading = true
			modal.err = nil
			env := modal.envSelected
			branch := modal.branch
			auto := modal.autoDeploy
			return m, func() tea.Msg {
				_, err := m.client.CreateDeploymentMapping(projectID, api.CreateMappingRequest{
					EnvironmentID: env,
					Branch:        branch,
					AutoDeploy:    auto,
				})
				return mappingCreatedMsg{err: err}
			}, false
		case "shift+tab", "up":
			modal.focused = createFieldAutoDeploy
		}
	}

	return m, nil, false
}

// ── Column widths ─────────────────────────────────────────────────────────────

const (
	wMapID         = 6
	wMapEnv        = 24
	wMapBranch     = 16
	wMapAutoDeploy = 4
	wMapUpdatedBy  = 20
)

func autoDeployCell(v bool) string {
	if v {
		return fgGreen + "yes" + fgReset
	}
	return fgRed + "no " + fgReset
}

func mappingRow(m api.DeploymentMapping) string {
	id := m.ID
	if len(id) > wMapID {
		id = id[:wMapID]
	}
	updatedAt := ""
	if !m.UpdatedAt.IsZero() {
		updatedAt = m.UpdatedAt.Format("2006-01-02 15:04")
	}
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %s  %-*s  %s",
		wMapID, id,
		wMapEnv, truncate(m.EnvironmentID, wMapEnv),
		wMapBranch, truncate(m.Branch, wMapBranch),
		autoDeployCell(m.AutoDeploy),
		wMapUpdatedBy, truncate(m.UpdatedBy, wMapUpdatedBy),
		updatedAt,
	)
}

func mappingHeader() string {
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %-*s  %-*s  %s",
		wMapID, "ID",
		wMapEnv, "ENVIRONMENT",
		wMapBranch, "BRANCH",
		wMapAutoDeploy, "AUTO",
		wMapUpdatedBy, "UPDATED BY",
		"UPDATED AT",
	)
}

// ── View ──────────────────────────────────────────────────────────────────────

func (m *mappingsModel) view(width, height int) string {
	s := newPaneStyles(width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = s.empty
	}

	lines[0] = s.title.Render(" Deployment Mappings")
	row := 1

	if m.loading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
		}
		return strings.Join(lines, "\n")
	}
	if m.err != nil {
		if row < height {
			lines[row] = styleError.Width(width).Render(fmt.Sprintf(" %v", m.err))
		}
		return strings.Join(lines, "\n")
	}
	if len(m.mappings) == 0 {
		if row < height {
			lines[row] = s.muted.Render(" No deployment mappings")
		}
		if m.createModal != nil {
			overlayModal(lines, m.renderCreateModal(width), height)
		}
		return strings.Join(lines, "\n")
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(width)
	lines[row] = headerStyle.Render(mappingHeader())
	row++

	contentRows := height - 2
	showScroll := len(m.mappings) > contentRows
	if showScroll {
		contentRows--
	}
	if contentRows < 1 {
		contentRows = 1
	}

	if m.cursor >= m.offset+contentRows {
		m.offset = m.cursor - contentRows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}

	end := m.offset + contentRows
	if end > len(m.mappings) {
		end = len(m.mappings)
	}

	for i := m.offset; i < end && row < height; i++ {
		line := mappingRow(m.mappings[i])
		if i == m.cursor {
			lines[row] = s.selected.Render(line)
		} else {
			lines[row] = s.normal.Render(line)
		}
		row++
	}

	if showScroll && row < height {
		lines[row] = s.muted.Render(fmt.Sprintf(" %d-%d / %d", m.offset+1, end, len(m.mappings)))
	}

	// Overlay modals — delete confirm takes priority over edit modal.
	if m.deleteModal != nil {
		modalStr := m.renderDeleteModal(width)
		overlayModal(lines, modalStr, height)
	} else if m.editModal != nil {
		modalStr := m.renderEditModal(width)
		overlayModal(lines, modalStr, height)
	} else if m.createModal != nil {
		// Overlay create modal if open.
		modalStr := m.renderCreateModal(width)
		overlayModal(lines, modalStr, height)
	}

	return strings.Join(lines, "\n")
}

// renderCreateModal renders the create-mapping form as a full-width bordered box.
//
// All inline text uses raw ANSI fg sequences (no \033[0m full resets) so the
// outer lipgloss Width() background stays consistent throughout every line.
func (m *mappingsModel) renderCreateModal(width int) string {
	inner := width - 2 // border only; no horizontal padding

	const labelW = 14

	bg := colorDark
	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(inner)

	modal := m.createModal
	inputW := inner - labelW // width of the input/combobox area

	ready := modal.envSelected != "" && modal.branch != ""

	// rawLine pads a raw-ANSI string to `inner` visible chars with dark bg.
	// We compute padW from `visibleW` (caller must track visible length).
	rawPad := func(content string, visibleW int) string {
		pad := inner - visibleW
		if pad < 0 {
			pad = 0
		}
		return bgDark + content + strings.Repeat(" ", pad) + fgReset
	}

	var lines []string
	blank := fullLine.Render("")

	lines = append(lines, titleBar.Render(" Create Deployment Mapping"))
	lines = append(lines, blank)

	if modal.envsLoading {
		lines = append(lines, fullLine.Render(fgMuted+"  Loading environments..."+fgReset))
		lines = append(lines, blank)
	} else if modal.envsErr != nil {
		lines = append(lines, fullLine.Render(fgRed+fmt.Sprintf("  Error: %v", modal.envsErr)+fgReset))
		lines = append(lines, blank)
	}

	// ── Environment combobox ──────────────────────────────────────────────────
	envFocused := modal.focused == createFieldEnv
	// When the dropdown is open the user is typing a filter; otherwise show
	// the confirmed selection (even when focused so they can see what's set).
	var displayText string
	if envFocused && modal.envDropdown {
		displayText = modal.envFilter
	} else {
		displayText = modal.envSelected
	}
	cursor := ""
	cursorW := 0
	if envFocused {
		cursor = "█"
		cursorW = 1
	}
	textPad := inputW - len(displayText) - cursorW
	if textPad < 0 {
		textPad = 0
	}
	var envLabelFg string
	if envFocused {
		envLabelFg = fgWhite
	} else {
		envLabelFg = fgMuted
	}
	envContent := bgDark + envLabelFg + fmt.Sprintf("%-*s", labelW, "Environment:") +
		bgBar + fgWhite + displayText + cursor + bgDark + strings.Repeat(" ", textPad)
	lines = append(lines, rawPad(envContent, inner))

	// Dropdown rows (only when focused and open).
	// Uses background colour only — no box-drawing chars — to avoid terminal
	// width-measurement quirks with multi-byte Unicode box characters.
	if envFocused && modal.envDropdown {
		filtered := modal.filteredEnvs()
		indent := strings.Repeat(" ", labelW)
		// Each item: labelW indent (bgDark) + marker(1) + text(inputW-1) = inner total
		itemTextW := inputW - 1

		end := modal.envListOffset + maxEnvDropdownItems
		if end > len(filtered) {
			end = len(filtered)
		}
		if len(filtered) == 0 {
			noMatch := fmt.Sprintf("%-*s", itemTextW, "  no matches")
			lines = append(lines, bgDark+indent+bgBar+fgMuted+" "+noMatch+bgDark+fgReset)
		} else {
			for i, env := range filtered[modal.envListOffset:end] {
				idx := modal.envListOffset + i
				envText := fmt.Sprintf("%-*s", itemTextW, truncate(env, itemTextW))
				if idx == modal.envCursor {
					lines = append(lines, bgDark+indent+bgBlue+fgWhite+">"+envText+bgDark+fgReset)
				} else {
					lines = append(lines, bgDark+indent+bgBar+fgWhite+" "+envText+bgDark+fgReset)
				}
			}
		}
		if len(filtered) > maxEnvDropdownItems {
			scrollText := fmt.Sprintf("%-*s", itemTextW, fmt.Sprintf("  %d-%d / %d ↑↓", modal.envListOffset+1, end, len(filtered)))
			lines = append(lines, bgDark+indent+bgBar+fgMuted+" "+scrollText+bgDark+fgReset)
		}
	}

	// ── Branch ────────────────────────────────────────────────────────────────
	branchFocused := modal.focused == createFieldBranch
	var branchLabelFg string
	if branchFocused {
		branchLabelFg = fgWhite
	} else {
		branchLabelFg = fgMuted
	}
	var branchText string
	var branchVisibleLen int
	if branchFocused {
		before := modal.branch[:modal.branchPos]
		after := modal.branch[modal.branchPos:]
		branchText = before + "█" + after
		branchVisibleLen = len(modal.branch) + 1
	} else {
		branchText = modal.branch
		branchVisibleLen = len(modal.branch)
	}
	var branchHintC string
	if branchFocused && !modal.branchDropdown {
		if n := len(modal.filteredBranchSuggestions()); n > 0 {
			branchHintC = fgMuted + fmt.Sprintf("  → %d", n) + fgReset
		}
	}
	branchPad := inputW - branchVisibleLen
	if branchPad < 0 {
		branchPad = 0
	}
	var branchContent string
	if branchHintC != "" {
		branchContent = bgDark + branchLabelFg + fmt.Sprintf("%-*s", labelW, "Branch:") +
			bgBar + fgWhite + branchText + bgDark + "  " + branchHintC
	} else {
		branchContent = bgDark + branchLabelFg + fmt.Sprintf("%-*s", labelW, "Branch:") +
			bgBar + fgWhite + branchText + bgDark + strings.Repeat(" ", branchPad)
	}
	lines = append(lines, rawPad(branchContent, inner))
	// Branch dropdown
	if branchFocused && modal.branchDropdown {
		filtered := modal.filteredBranchSuggestions()
		indent := strings.Repeat(" ", labelW)
		itemW := inputW - 1
		end := modal.branchDropdownOffset + maxBranchDropdownItems
		if end > len(filtered) {
			end = len(filtered)
		}
		if len(filtered) == 0 {
			noMatch := bgDark + indent + bgBar + fgMuted + " " + fmt.Sprintf("%-*s", itemW, "  no matches") + bgDark
			lines = append(lines, rawPad(noMatch, inner))
		} else {
			for i, b := range filtered[modal.branchDropdownOffset:end] {
				idx := modal.branchDropdownOffset + i
				itemText := fmt.Sprintf("%-*s", itemW, truncate(b, itemW))
				if idx == modal.branchDropdownCursor {
					lines = append(lines, bgDark+indent+bgBlue+fgWhite+">"+itemText+bgDark+fgReset)
				} else {
					lines = append(lines, bgDark+indent+bgBar+fgWhite+" "+itemText+bgDark+fgReset)
				}
			}
			if len(filtered) > maxBranchDropdownItems {
				scrollText := fmt.Sprintf("%-*s", itemW, fmt.Sprintf("  %d-%d / %d ↑↓", modal.branchDropdownOffset+1, end, len(filtered)))
				lines = append(lines, bgDark+indent+bgBar+fgMuted+" "+scrollText+bgDark+fgReset)
			}
		}
	}

	// ── Auto Deploy ───────────────────────────────────────────────────────────
	autoFocused := modal.focused == createFieldAutoDeploy
	box := "[ ]"
	if modal.autoDeploy {
		box = "[x]"
	}
	autoLabel := "Auto Deploy:"
	if autoFocused {
		autoContent := bgDark + bgBlue + fgWhite + fmt.Sprintf("%-*s", labelW, autoLabel) + box + bgDark
		lines = append(lines, rawPad(autoContent, inner))
	} else {
		autoContent := bgDark + fgMuted + fmt.Sprintf("%-*s", labelW, autoLabel) + fgWhite + box + bgDark
		lines = append(lines, rawPad(autoContent, inner))
	}

	lines = append(lines, blank)

	// ── Error message ─────────────────────────────────────────────────────────
	if modal.err != nil {
		errContent := bgDark + fgRed + fmt.Sprintf("  %v", modal.err) + bgDark
		lines = append(lines, rawPad(errContent, inner))
	}

	// ── Create button (lower left) ────────────────────────────────────────────
	var btnText string
	if modal.loading {
		btnText = "  Creating...  "
	} else {
		btnText = "  Create mapping  "
	}
	btnW := len(btnText)
	var btn string
	if modal.focused == createFieldButton && ready {
		btn = bgBlue + fgWhite + btnText + bgDark + fgReset
	} else if ready {
		btn = bgDark + fgWhite + btnText + fgReset
	} else {
		btn = bgDark + fgMuted + btnText + fgReset
	}
	btnPad := inner - btnW
	if btnPad < 0 {
		btnPad = 0
	}
	lines = append(lines, rawPad(btn+strings.Repeat(" ", btnPad), inner))

	// ── Footer ────────────────────────────────────────────────────────────────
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

// overlayModal centres modalStr vertically over lines (in-place).
func overlayModal(lines []string, modalStr string, height int) {
	modalLines := strings.Split(modalStr, "\n")
	fgH := len(modalLines)
	startY := (height - fgH) / 2
	if startY < 0 {
		startY = 0
	}
	for i, mLine := range modalLines {
		if r := startY + i; r >= 0 && r < height {
			lines[r] = mLine
		}
	}
}

// renderEditModal renders the edit/delete mapping dialog.
func (m *mappingsModel) renderEditModal(width int) string {
	if m.editModal.workflowPhase != workflowPhaseIdle {
		return m.renderEditModalWorkflow(width)
	}
	inner := width - 2 // border only; no horizontal padding

	const labelW = 14

	bg := colorDark
	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(inner)

	modal := m.editModal
	locked := isProtectedEnv(modal.mapping.EnvironmentID) && !m.hasAdminRole
	inputW := inner - labelW

	rawPad := func(content string, visibleW int) string {
		pad := inner - visibleW
		if pad < 0 {
			pad = 0
		}
		return bgDark + content + strings.Repeat(" ", pad) + fgReset
	}

	var lines []string
	blank := fullLine.Render("")

	lines = append(lines, titleBar.Render(" Update Deployment Mapping"))
	lines = append(lines, blank)

	// ── Environment (read-only) ───────────────────────────────────────────────
	envContent := bgDark + fgMuted + fmt.Sprintf("%-*s", labelW, "Environment:") + fgWhite + modal.mapping.EnvironmentID
	lines = append(lines, rawPad(envContent, labelW+len(modal.mapping.EnvironmentID)))

	// ── Branch ────────────────────────────────────────────────────────────────
	branchFocused := modal.focused == editFieldBranch && !locked
	var branchLabelFg, branchFieldBg, branchText string
	var branchVisibleLen int
	if locked {
		branchLabelFg = fgMuted
		branchFieldBg = bgDark
		branchText = modal.branch
		branchVisibleLen = len(modal.branch)
	} else if branchFocused {
		branchLabelFg = fgWhite
		branchFieldBg = bgBar
		before := modal.branch[:modal.branchPos]
		after := modal.branch[modal.branchPos:]
		branchText = before + "█" + after
		branchVisibleLen = len(modal.branch) + 1
	} else {
		branchLabelFg = fgMuted
		branchFieldBg = bgBar
		branchText = modal.branch
		branchVisibleLen = len(modal.branch)
	}
	var branchHint string
	if !locked && modal.focused == editFieldBranch && !modal.branchDropdown {
		if n := len(modal.filteredBranchSuggestions()); n > 0 {
			branchHint = fgMuted + fmt.Sprintf("  → %d", n) + fgReset
		}
	}
	branchPad := inputW - branchVisibleLen
	if branchPad < 0 {
		branchPad = 0
	}
	var branchContent string
	if branchHint != "" {
		// Hint sits just 2 spaces after the text; remaining width is dark bg.
		branchContent = bgDark + branchLabelFg + fmt.Sprintf("%-*s", labelW, "Branch:") +
			branchFieldBg + fgWhite + branchText + bgDark + "  " + branchHint
	} else {
		branchContent = bgDark + branchLabelFg + fmt.Sprintf("%-*s", labelW, "Branch:") +
			branchFieldBg + fgWhite + branchText + bgDark + strings.Repeat(" ", branchPad)
	}
	lines = append(lines, rawPad(branchContent, inner))

	// ── Branch autocomplete dropdown ─────────────────────────────────────────
	if !locked && modal.focused == editFieldBranch {
		if modal.branchDropdown {
			filtered := modal.filteredBranchSuggestions()
			indent := strings.Repeat(" ", labelW)
			itemW := inputW - 1 // 1 char for marker
			end := modal.branchDropdownOffset + maxBranchDropdownItems
			if end > len(filtered) {
				end = len(filtered)
			}
			if len(filtered) == 0 {
				noMatch := bgDark + indent + bgBar + fgMuted + " " + fmt.Sprintf("%-*s", itemW, "  no matches") + bgDark
				lines = append(lines, rawPad(noMatch, inner))
			} else {
				for i, b := range filtered[modal.branchDropdownOffset:end] {
					idx := modal.branchDropdownOffset + i
					itemText := fmt.Sprintf("%-*s", itemW, truncate(b, itemW))
					if idx == modal.branchDropdownCursor {
						lines = append(lines, bgDark+indent+bgBlue+fgWhite+">"+itemText+bgDark+fgReset)
					} else {
						lines = append(lines, bgDark+indent+bgBar+fgWhite+" "+itemText+bgDark+fgReset)
					}
				}
				if len(filtered) > maxBranchDropdownItems {
					scrollText := fmt.Sprintf("%-*s", itemW, fmt.Sprintf("  %d-%d / %d ↑↓", modal.branchDropdownOffset+1, end, len(filtered)))
					lines = append(lines, bgDark+indent+bgBar+fgMuted+" "+scrollText+bgDark+fgReset)
				}
			}
		}
	}

	// ── Auto Deploy ───────────────────────────────────────────────────────────
	autoFocused := modal.focused == editFieldAutoDeploy && !locked
	box := "[ ]"
	if modal.autoDeploy {
		box = "[x]"
	}
	var autoContent string
	if locked {
		autoContent = bgDark + fgMuted + fmt.Sprintf("%-*s", labelW, "Auto Deploy:") + fgMuted + box + bgDark
	} else if autoFocused {
		autoContent = bgDark + bgBlue + fgWhite + fmt.Sprintf("%-*s", labelW, "Auto Deploy:") + box + bgDark
	} else {
		autoContent = bgDark + fgMuted + fmt.Sprintf("%-*s", labelW, "Auto Deploy:") + fgWhite + box + bgDark
	}
	lines = append(lines, rawPad(autoContent, inner))

	lines = append(lines, blank)

	// ── Buttons ───────────────────────────────────────────────────────────────
	const updateText = "  Update  "
	const updateW = len(updateText)

	hasChanges := modal.branch != modal.mapping.Branch || modal.autoDeploy != modal.mapping.AutoDeploy

	var updateBtn string
	if locked || !hasChanges {
		updateBtn = bgDark + fgMuted + updateText + bgDark
	} else if modal.focused == editFieldUpdate {
		updateBtn = bgBlue + fgWhite + updateText + bgDark
	} else {
		updateBtn = bgDark + fgWhite + updateText + bgDark
	}

	btnPad := inner - updateW
	if btnPad < 0 {
		btnPad = 0
	}
	btnLine := updateBtn + strings.Repeat(" ", btnPad)
	lines = append(lines, rawPad(btnLine, inner))

	if locked {
		lines = append(lines, blank)
		noAccessMsg := bgDark + fgMuted + "  Only platform engineering members can edit mappings for protected environments." + bgDark
		lines = append(lines, rawPad(noAccessMsg, inner))
	}

	if modal.err != nil {
		lines = append(lines, blank)
		errContent := bgDark + fgRed + fmt.Sprintf("  %v", modal.err) + bgDark
		lines = append(lines, rawPad(errContent, inner))
	}

	const footerText = "ctrl+d delete   esc to close"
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

// renderEditModalWorkflow renders the progressive workflow log inside the edit modal.
func (m *mappingsModel) renderEditModalWorkflow(width int) string {
	inner := width - 2

	const labelW = 14

	bg := colorDark
	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(inner)

	modal := m.editModal

	rawPad := func(content string, visibleW int) string {
		pad := inner - visibleW
		if pad < 0 {
			pad = 0
		}
		return bgDark + content + strings.Repeat(" ", pad) + fgReset
	}

	var lines []string
	blank := fullLine.Render("")

	lines = append(lines, titleBar.Render(" Update Deployment Mapping"))
	lines = append(lines, blank)

	// Environment and branch (read-only summary)
	envContent := bgDark + fgMuted + fmt.Sprintf("%-*s", labelW, "Environment:") + fgWhite + modal.mapping.EnvironmentID
	lines = append(lines, rawPad(envContent, labelW+len(modal.mapping.EnvironmentID)))
	branchContent := bgDark + fgMuted + fmt.Sprintf("%-*s", labelW, "Branch:") + fgWhite + modal.branch
	lines = append(lines, rawPad(branchContent, labelW+len(modal.branch)))
	lines = append(lines, blank)

	// Progressive log entries
	for _, entry := range modal.workflowLog {
		if entry.spinning {
			lines = append(lines, fullLine.Render(fmt.Sprintf("  %s  %s", m.spinner.View(), entry.text)))
		} else if entry.icon != "" {
			lines = append(lines, fullLine.Render("  "+entry.icon+"  "+entry.text))
		} else {
			lines = append(lines, fullLine.Render(fgMuted+entry.text+fgReset))
		}
	}

	// Action buttons
	if len(modal.workflowButtons) > 0 {
		lines = append(lines, blank)

		// Build label strings and compute visible widths (ASCII len is correct for non-emoji labels).
		type btnSpec struct {
			styled string
			visW   int
		}
		var specs []btnSpec
		totalW := 0
		for i, btn := range modal.workflowButtons {
			label := "  " + btn.label + "  "
			visW := visualLen(label)
			var styled string
			if btn.disabled {
				if i == modal.workflowBtnCursor {
					styled = bgBar + fgMuted + label + bgDark
				} else {
					styled = bgDark + fgMuted + label + bgDark
				}
			} else if i == modal.workflowBtnCursor {
				styled = bgBlue + fgWhite + label + bgDark
			} else {
				styled = bgDark + fgMuted + label + bgDark
			}
			specs = append(specs, btnSpec{styled: styled, visW: visW})
			totalW += visW
		}

		spacerW := inner - totalW
		var btnLine string
		if len(specs) == 1 {
			if spacerW < 0 {
				spacerW = 0
			}
			btnLine = specs[0].styled + strings.Repeat(" ", spacerW)
		} else {
			gap := spacerW / (len(specs) - 1)
			if gap < 2 {
				gap = 2
			}
			sep := bgDark + strings.Repeat(" ", gap)
			var parts []string
			for _, s := range specs {
				parts = append(parts, s.styled)
			}
			btnLine = strings.Join(parts, sep)
		}
		lines = append(lines, rawPad(btnLine, inner))
	}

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

// handleDeleteModalKey processes key events for the delete confirmation dialog.
func (m mappingsModel) handleDeleteModalKey(projectID string, msg tea.KeyMsg) (mappingsModel, tea.Cmd, bool) {
	modal := m.deleteModal
	key := msg.String()

	if key == "esc" {
		m.deleteModal = nil
		return m, nil, false
	}

	switch modal.focused {
	case deleteConfirmFieldInput:
		switch key {
		case "tab", "down", "enter":
			if modal.input == modal.targetEnv {
				modal.focused = deleteConfirmFieldButton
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

	case deleteConfirmFieldButton:
		switch key {
		case "enter", " ":
			if modal.input == modal.targetEnv && !modal.loading {
				modal.loading = true
				mid := modal.mappingID
				return m, func() tea.Msg {
					err := m.client.DeleteDeploymentMapping(projectID, mid)
					return mappingDeletedMsg{err: err}
				}, false
			}
		case "tab", "down", "shift+tab", "up":
			modal.focused = deleteConfirmFieldInput
		}
	}

	return m, nil, false
}

// renderDeleteModal renders the delete confirmation dialog.
func (m *mappingsModel) renderDeleteModal(width int) string {
	inner := width - 2 // border only; no horizontal padding

	const labelW = 16

	modal := m.deleteModal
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

	lines = append(lines, titleBar.Render(" Delete Deployment Mapping"))
	lines = append(lines, blank)

	// Warning
	warnText := "  This action cannot be undone."
	lines = append(lines, rawPad(bgDark+fgRed+warnText+bgDark, len(warnText)))
	lines = append(lines, blank)

	// Instruction
	instrText := "  Type the name of the environment to delete:"
	lines = append(lines, rawPad(bgDark+fgWhite+instrText+bgDark, len(instrText)))
	lines = append(lines, blank)

	// Input field
	inputFocused := modal.focused == deleteConfirmFieldInput
	var labelFg, fieldBg, inputText string
	var visibleLen int
	if inputFocused {
		labelFg = fgWhite
		fieldBg = bgBar
		before := modal.input[:modal.inputPos]
		after := modal.input[modal.inputPos:]
		inputText = before + "\u2588" + after
		visibleLen = len(modal.input) + 1
	} else {
		labelFg = fgMuted
		fieldBg = bgBar
		inputText = modal.input
		visibleLen = len(modal.input)
	}
	inputPad := inputW - visibleLen
	if inputPad < 0 {
		inputPad = 0
	}
	inputContent := bgDark + labelFg + fmt.Sprintf("%-*s", labelW, "Environment:") +
		fieldBg + fgWhite + inputText + bgDark + strings.Repeat(" ", inputPad)
	lines = append(lines, rawPad(inputContent, inner))
	lines = append(lines, blank)

	// Delete button — left-aligned
	confirmed := modal.input == modal.targetEnv
	const deleteBtnText = "  Delete mapping  "
	const deleteBtnW = len(deleteBtnText)
	var deleteBtn string
	if modal.focused == deleteConfirmFieldButton && confirmed {
		deleteBtn = bgRed + fgWhite + deleteBtnText + bgDark
	} else if confirmed {
		deleteBtn = bgDark + fgRed + deleteBtnText + bgDark
	} else {
		deleteBtn = bgDark + fgMuted + deleteBtnText + bgDark
	}
	btnPad := inner - deleteBtnW
	if btnPad < 0 {
		btnPad = 0
	}
	lines = append(lines, rawPad(deleteBtn+strings.Repeat(" ", btnPad), inner))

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
