package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

// ── message types ─────────────────────────────────────────────────────────────

type envsListLoadedMsg struct {
	envs []api.Environment
	err  error
}

type envTypesLoadedMsg struct {
	types      []api.EnvironmentType
	sourceType string // the source env's type (for clone pre-select)
	err        error
}

type envCloneAttrsLoadedMsg struct {
	attrs []api.EnvironmentAttribute
	err   error
}

type envCreatedMsg struct {
	envID string
	err   error
}

type envDeletedMsg struct {
	err error
}

// ── Delete-confirm modal ───────────────────────────────────────────────────────

const (
	envDeleteFieldInput = iota
	envDeleteFieldButton
)

type envDeleteModal struct {
	envID        string
	input        string
	inputPos     int
	focused      int
	loading      bool
	err          error
	hasAdminRole bool
}

type envsAttrsLoadedMsg struct {
	envID string
	attrs []api.EnvironmentAttribute
	err   error
}

type envsAttrsSavedMsg struct {
	err error
}

type envDepsLoadedMsg struct {
	envID string
	deps  []api.Deployment
	err   error
}

type envBranchesLoadedMsg struct {
	envID          string
	excludeRelease bool
	mappings       []api.DeploymentMapping
	err            error
}

// ── right-pane tabs ───────────────────────────────────────────────────────────

type envRightTab int

const (
	envTabInfo envRightTab = iota
	envTabDeploys
	envTabBranches
	envTabCount
)

var envTabLabels = []string{"[I]nfo", "[D]eployments", "[B] Deployed branches"}

// ── focus ─────────────────────────────────────────────────────────────────────

type envsFocus int

const (
	envsFocusEnvList envsFocus = iota
	envsFocusTabBar
	envsFocusContent
)

// Which row in the Info attribute list is "active" (editing or save-btn).
type envInfoFocus int

const (
	envInfoFocusAttrList envInfoFocus = iota
	envInfoFocusSaveBtn
	envInfoFocusCancelBtn
)

// ── attribute entry ───────────────────────────────────────────────────────────

type envAttrEntry struct {
	key         string
	value       string
	originalKey string // empty for brand-new entries
	original    string // empty for brand-new entries
	isNew       bool   // true if added this session
	deleted     bool   // soft-deleted: shown dimmed, removed on save
}

func (e envAttrEntry) isDirty() bool {
	if e.deleted {
		return true
	}
	if e.isNew && e.key != "" {
		return true
	}
	return e.key != e.originalKey || e.value != e.original
}

// ── model ─────────────────────────────────────────────────────────────────────

type envsModel struct {
	client  *api.Client
	envs    []api.Environment
	cursor  int
	offset  int
	loading bool
	loaded  bool
	err     error
	spinner spinner.Model

	focus envsFocus
	tab   envRightTab

	// Info tab — attributes
	attrLoading bool
	attrLoaded  bool
	attrEnvID   string
	attrErr     error
	attrs       []envAttrEntry
	attrCursor  int // which attribute row is selected
	infoFocus   envInfoFocus
	attrEditing bool
	attrEditKey bool // true=editing key, false=editing value
	attrInput   textinput.Model
	attrSaving  bool
	attrSaveErr error

	// Deployments tab
	depsLoading     bool
	depsLoaded      bool
	depsEnvID       string
	depsErr         error
	deps            []api.Deployment
	depCursor       int
	depOffset       int
	depFilterActive bool
	depFilter       string
	depFilterInput  textinput.Model
	depModal        *deploymentInfoModal

	// Create / clone modal
	createModal        *envCreateModal
	pendingSelectEnvID string // after create, select this env when list reloads

	// Delete confirm modal
	deleteModal *envDeleteModal

	hasAdminRole bool

	// Deployed branches tab
	branchMappingsLoading        bool
	branchMappingsLoaded         bool
	branchMappingsEnvID          string
	branchMappingsErr            error
	branchMappings               []api.DeploymentMapping
	branchMappingsCursor         int
	branchMappingsOffset         int
	branchMappingsIncludeRelease bool // checkbox: include 'release' branch (default true)
	branchMappingsFilterActive   bool
	branchMappingsFilter         string
	branchMappingsFilterInput    textinput.Model
}

func newEnvsModel(client *api.Client) envsModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	ti := textinput.New()
	ti.Prompt = ""
	fi := textinput.New()
	fi.Prompt = ""
	fi.Placeholder = "filter by project..."
	bi := textinput.New()
	bi.Prompt = ""
	bi.Placeholder = "filter by updated by..."
	return envsModel{client: client, spinner: s, attrInput: ti, depFilterInput: fi, branchMappingsFilterInput: bi}
}

func (m envsModel) selectedEnv() *api.Environment {
	if len(m.envs) == 0 || m.cursor >= len(m.envs) {
		return nil
	}
	return &m.envs[m.cursor]
}

func (m envsModel) isTextInputActive() bool {
	if m.createModal != nil || m.deleteModal != nil {
		return true
	}
	return m.attrEditing || m.depFilterActive || m.branchMappingsFilterActive
}

func (m envsModel) isDirty() bool {
	for _, e := range m.attrs {
		if e.isDirty() {
			return true
		}
	}
	return false
}

// ── lazy loading ──────────────────────────────────────────────────────────────

func (m envsModel) ensureLoaded() (envsModel, tea.Cmd) {
	if m.loaded || m.loading {
		return m, nil
	}
	m.loading = true
	return m, tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			envs, err := m.client.ListEnvironments()
			return envsListLoadedMsg{envs: envs, err: err}
		},
	)
}

func (m envsModel) ensureAttrsLoaded() (envsModel, tea.Cmd) {
	env := m.selectedEnv()
	if env == nil {
		return m, nil
	}
	if m.attrLoaded && m.attrEnvID == env.ID {
		return m, nil
	}
	if m.attrLoading {
		return m, nil
	}
	m.attrLoading = true
	m.attrLoaded = false
	m.attrEnvID = env.ID
	m.attrErr = nil
	m.attrCursor = 0
	m.infoFocus = envInfoFocusAttrList
	envID := env.ID
	return m, tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			attrs, err := m.client.GetEnvironmentAttributes(envID)
			return envsAttrsLoadedMsg{envID: envID, attrs: attrs, err: err}
		},
	)
}

func (m envsModel) ensureBranchMappingsLoaded() (envsModel, tea.Cmd) {
	env := m.selectedEnv()
	if env == nil {
		return m, nil
	}
	excludeRelease := !m.branchMappingsIncludeRelease
	if m.branchMappingsLoaded && m.branchMappingsEnvID == env.ID {
		return m, nil
	}
	if m.branchMappingsLoading {
		return m, nil
	}
	m.branchMappingsLoading = true
	m.branchMappingsLoaded = false
	m.branchMappingsEnvID = env.ID
	m.branchMappingsErr = nil
	m.branchMappingsCursor = 0
	m.branchMappingsOffset = 0
	envID := env.ID
	return m, tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			mappings, err := m.client.ListEnvDeploymentMappings(envID, excludeRelease)
			return envBranchesLoadedMsg{envID: envID, excludeRelease: excludeRelease, mappings: mappings, err: err}
		},
	)
}

func (m envsModel) ensureDepsLoaded() (envsModel, tea.Cmd) {
	env := m.selectedEnv()
	if env == nil {
		return m, nil
	}
	if m.depsLoaded && m.depsEnvID == env.ID {
		return m, nil
	}
	if m.depsLoading {
		return m, nil
	}
	m.depsLoading = true
	m.depsLoaded = false
	m.depsEnvID = env.ID
	m.depsErr = nil
	m.depCursor = 0
	m.depOffset = 0
	envID := env.ID
	return m, tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			deps, err := m.client.ListEnvDeployments(envID, 100)
			return envDepsLoadedMsg{envID: envID, deps: deps, err: err}
		},
	)
}

// ── update ────────────────────────────────────────────────────────────────────

func (m envsModel) update(msg tea.Msg) (envsModel, tea.Cmd, bool) {
	// Pass non-key msgs to active textinput so cursor blinks correctly.
	if _, isKey := msg.(tea.KeyMsg); !isKey {
		if m.createModal != nil {
			// Only forward to text inputs for cursor/blink messages.
			// API result messages (envTypesLoadedMsg etc.) must reach the switch below.
			switch msg.(type) {
			case envTypesLoadedMsg, envCloneAttrsLoadedMsg, envCreatedMsg, envDeletedMsg, spinner.TickMsg:
				// fall through to the switch statement
			default:
				modal := m.createModal
				if modal.focused == createEnvFieldAttrs && modal.attrEditing {
					var cmd tea.Cmd
					modal.attrInput, cmd = modal.attrInput.Update(msg)
					m.createModal = modal
					return m, cmd, false
				}
			}
		}
		if m.attrEditing {
			var cmd tea.Cmd
			m.attrInput, cmd = m.attrInput.Update(msg)
			return m, cmd, false
		}
		if m.depFilterActive {
			var cmd tea.Cmd
			m.depFilterInput, cmd = m.depFilterInput.Update(msg)
			return m, cmd, false
		}
		if m.branchMappingsFilterActive {
			var cmd tea.Cmd
			m.branchMappingsFilterInput, cmd = m.branchMappingsFilterInput.Update(msg)
			return m, cmd, false
		}
	}

	switch msg := msg.(type) {
	case envsListLoadedMsg:
		m.loading = false
		m.loaded = true
		retryLoad := tea.Batch(m.spinner.Tick, func() tea.Msg {
			envs, err := m.client.ListEnvironments()
			return envsListLoadedMsg{envs: envs, err: err}
		})
		if cmd := unauthorizedRetryCmd(msg.err, retryLoad); cmd != nil {
			m.loaded = false
			m.loading = false
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		m.envs = msg.envs
		if m.pendingSelectEnvID != "" {
			for i, e := range m.envs {
				if e.ID == m.pendingSelectEnvID {
					m.cursor = i
					break
				}
			}
			m.pendingSelectEnvID = ""
		}
		return m, nil, false

	case envsAttrsLoadedMsg:
		if msg.envID != m.attrEnvID {
			return m, nil, false // stale response
		}
		m.attrLoading = false
		m.attrLoaded = true
		envID := msg.envID
		retryAttrs := tea.Batch(m.spinner.Tick, func() tea.Msg {
			attrs, err := m.client.GetEnvironmentAttributes(envID)
			return envsAttrsLoadedMsg{envID: envID, attrs: attrs, err: err}
		})
		if cmd := unauthorizedRetryCmd(msg.err, retryAttrs); cmd != nil {
			m.attrLoading = false
			m.attrLoaded = false
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		if msg.err == nil {
			m.attrs = make([]envAttrEntry, len(msg.attrs))
			for i, a := range msg.attrs {
				m.attrs[i] = envAttrEntry{key: a.Key, value: a.Value, originalKey: a.Key, original: a.Value}
			}
		}
		return m, nil, false

	case envsAttrsSavedMsg:
		m.attrSaving = false
		if cmd := unauthorizedCmd(msg.err); cmd != nil {
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		if msg.err == nil {
			// Update originals so dirty state resets.
			kept := m.attrs[:0]
			for _, e := range m.attrs {
				if !e.deleted {
					e.originalKey = e.key
					e.original = e.value
					e.isNew = false
					kept = append(kept, e)
				}
			}
			m.attrs = kept
			if m.attrCursor >= len(m.attrs) {
				m.attrCursor = len(m.attrs) - 1
			}
			if m.attrCursor < 0 {
				m.attrCursor = 0
			}
		}
		return m, nil, false

	case envDepsLoadedMsg:
		if msg.envID != m.depsEnvID {
			return m, nil, false // stale
		}
		m.depsLoading = false
		m.depsLoaded = true
		envID := msg.envID
		retryDeps := tea.Batch(m.spinner.Tick, func() tea.Msg {
			deps, err := m.client.ListEnvDeployments(envID, 100)
			return envDepsLoadedMsg{envID: envID, deps: deps, err: err}
		})
		if cmd := unauthorizedRetryCmd(msg.err, retryDeps); cmd != nil {
			m.depsLoading = false
			m.depsLoaded = false
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		if msg.err == nil {
			m.deps = msg.deps
		}
		return m, nil, false

	case envBranchesLoadedMsg:
		if msg.envID != m.branchMappingsEnvID {
			return m, nil, false // stale
		}
		m.branchMappingsLoading = false
		m.branchMappingsLoaded = true
		envID, excludeRelease := msg.envID, msg.excludeRelease
		retryBranches := tea.Batch(m.spinner.Tick, func() tea.Msg {
			mappings, err := m.client.ListEnvDeploymentMappings(envID, excludeRelease)
			return envBranchesLoadedMsg{envID: envID, excludeRelease: excludeRelease, mappings: mappings, err: err}
		})
		if cmd := unauthorizedRetryCmd(msg.err, retryBranches); cmd != nil {
			m.branchMappingsLoading = false
			m.branchMappingsLoaded = false
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		if msg.err == nil {
			m.branchMappings = msg.mappings
		}
		return m, nil, false

	case deploymentInfoLoadedMsg:
		if m.depModal != nil {
			if cmd := unauthorizedRetryCmd(msg.err, m.depModal.retry); cmd != nil {
				m.depModal = nil
				return m, cmd, false
			}
			m.depModal.loading = false
			if msg.err != nil {
				return m, showErrCmd(msg.err), false
			}
			m.depModal.info = msg.info
		}
		return m, nil, false

	case envTypesLoadedMsg:
		if m.createModal != nil {
			if msg.err != nil {
				m.createModal.err = msg.err
				m.createModal.typesLoading = false
			} else {
				m.createModal.setEnvTypes(msg.types, msg.sourceType)
			}
		}
		return m, nil, false

	case envCloneAttrsLoadedMsg:
		if m.createModal != nil && m.createModal.attrsLoading {
			m.createModal.attrsLoading = false
			if msg.err != nil {
				m.createModal.err = msg.err
			} else {
				cloned := make([]envAttrEntry, len(msg.attrs))
				for i, a := range msg.attrs {
					cloned[i] = envAttrEntry{key: a.Key, value: a.Value, isNew: true}
				}
				m.createModal.attrs = cloned
			}
		}
		return m, nil, false

	case envCreatedMsg:
		if m.createModal != nil {
			m.createModal.saving = false
			if msg.err != nil {
				m.createModal.err = msg.err
			} else {
				m.createModal = nil
				// Reload env list and try to move cursor to the new env.
				m.loaded = false
				m.loading = false
				m, cmd := m.ensureLoaded()
				m.pendingSelectEnvID = msg.envID
				return m, cmd, false
			}
		}
		return m, nil, false

	case envDeletedMsg:
		if m.deleteModal != nil {
			m.deleteModal.loading = false
			if msg.err != nil {
				m.deleteModal.err = msg.err
			} else {
				m.deleteModal = nil
				m.loaded = false
				m.loading = false
				m, cmd := m.ensureLoaded()
				return m, cmd, false
			}
		}
		return m, nil, false

	case spinner.TickMsg:
		if m.loading || m.attrLoading || m.attrSaving || m.depsLoading || m.branchMappingsLoading ||
			(m.depModal != nil && m.depModal.loading) ||
			(m.createModal != nil && m.createModal.isLoading()) ||
			(m.deleteModal != nil && m.deleteModal.loading) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd, false
		}

	case tea.KeyMsg:
		if m.deleteModal != nil {
			return m.updateDeleteModal(msg)
		}
		if m.createModal != nil {
			return m.updateCreateModal(msg)
		}
		switch m.focus {
		case envsFocusEnvList:
			return m.updateEnvList(msg)

		case envsFocusTabBar:
			return m.updateTabBar(msg)

		case envsFocusContent:
			// Tab-jump shortcuts work from content just like from the tab bar,
			// unless a text input (edit field or filter) is active.
			if !m.isTextInputActive() {
				switch msg.String() {
				case "i":
					m.tab = envTabInfo
					m.focus = envsFocusTabBar
					var cmd tea.Cmd
					m, cmd = m.ensureAttrsLoaded()
					return m, cmd, false
				case "d":
					m.tab = envTabDeploys
					m.focus = envsFocusTabBar
					var cmd tea.Cmd
					m, cmd = m.ensureDepsLoaded()
					return m, cmd, false
				case "b":
					m.tab = envTabBranches
					m.focus = envsFocusTabBar
					var cmd tea.Cmd
					m, cmd = m.ensureBranchMappingsLoaded()
					return m, cmd, false
				}
			}
			return m.updateContent(msg)
		}
	}
	return m, nil, false
}

func (m envsModel) updateEnvList(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	switch msg.String() {
	case "up":
		if m.cursor > 0 {
			m.cursor--
			if m.cursor < m.offset {
				m.offset--
			}
			// Reset data for new selection.
			m.attrLoaded = false
			m.attrLoading = false
			m.attrs = nil
			m.depsLoaded = false
			m.depsLoading = false
			m.deps = nil
			m.branchMappingsLoaded = false
			m.branchMappingsLoading = false
			m.branchMappings = nil
		} else {
			return m, nil, true // back to root
		}
	case "down":
		if m.cursor < len(m.envs)-1 {
			m.cursor++
			m.attrLoaded = false
			m.attrLoading = false
			m.attrs = nil
			m.depsLoaded = false
			m.depsLoading = false
			m.deps = nil
			m.branchMappingsLoaded = false
			m.branchMappingsLoading = false
			m.branchMappings = nil
		}
	case "enter", "right":
		if len(m.envs) > 0 {
			m.focus = envsFocusTabBar
			var cmd tea.Cmd
			switch m.tab {
			case envTabDeploys:
				m, cmd = m.ensureDepsLoaded()
			case envTabBranches:
				m, cmd = m.ensureBranchMappingsLoaded()
			default:
				m, cmd = m.ensureAttrsLoaded()
			}
			return m, cmd, false
		}
	case "ctrl+d":
		if env := m.selectedEnv(); env != nil {
			m.deleteModal = &envDeleteModal{envID: env.ID, hasAdminRole: m.hasAdminRole}
			return m, nil, false
		}
	case "ctrl+n":
		modal := newEnvCreateModal(m.existingEnvIDs())
		modal.hasAdminRole = m.hasAdminRole
		m.createModal = modal
		return m, tea.Batch(m.spinner.Tick, m.loadEnvTypesCmd("")), false
	case "ctrl+r":
		if env := m.selectedEnv(); env != nil {
			attrsLoaded := m.attrLoaded && m.attrEnvID == env.ID
			m.createModal = newEnvCloneModal(*env, m.existingEnvIDs(), attrsLoaded, m.attrs)
			m.createModal.hasAdminRole = m.hasAdminRole
			cmds := []tea.Cmd{m.spinner.Tick, m.loadEnvTypesCmd(env.EnvironmentType)}
			if !attrsLoaded {
				envID := env.ID
				cmds = append(cmds, func() tea.Msg {
					attrs, err := m.client.GetEnvironmentAttributes(envID)
					return envCloneAttrsLoadedMsg{attrs: attrs, err: err}
				})
			}
			return m, tea.Batch(cmds...), false
		}
	}
	return m, nil, false
}

func (m envsModel) existingEnvIDs() []string {
	ids := make([]string, len(m.envs))
	for i, e := range m.envs {
		ids[i] = e.ID
	}
	return ids
}

func (m envsModel) loadEnvTypesCmd(sourceType string) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		types, err := client.ListEnvironmentTypes()
		return envTypesLoadedMsg{types: types, sourceType: sourceType, err: err}
	}
}

func (m envsModel) updateCreateModal(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	modal := m.createModal
	key := msg.String()

	if modal.saving {
		return m, nil, false
	}

	// Esc: close dropdown first, then close modal.
	if key == "esc" {
		if modal.typeDropdown {
			modal.typeDropdown = false
			modal.typeFilter = ""
			m.createModal = modal
			return m, nil, false
		}
		m.createModal = nil
		return m, nil, false
	}

	// While editing an attribute cell.
	if modal.focused == createEnvFieldAttrs && modal.attrEditing {
		switch key {
		case "tab":
			if modal.attrEditKey {
				modal.attrs[modal.attrCursor].key = modal.attrInput.Value()
				modal.attrEditKey = false
				modal.attrInput.SetValue(modal.attrs[modal.attrCursor].value)
			} else {
				modal.attrs[modal.attrCursor].value = modal.attrInput.Value()
				modal.attrEditKey = true
				modal.attrInput.SetValue(modal.attrs[modal.attrCursor].key)
			}
			modal.attrInput.CursorEnd()
			cmd := modal.attrInput.Focus()
			m.createModal = modal
			return m, cmd, false
		case "enter":
			if modal.attrEditKey {
				modal.attrs[modal.attrCursor].key = modal.attrInput.Value()
			} else {
				modal.attrs[modal.attrCursor].value = modal.attrInput.Value()
			}
			modal.attrEditing = false
			modal.attrInput.Blur()
			m.createModal = modal
			return m, nil, false
		default:
			var cmd tea.Cmd
			modal.attrInput, cmd = modal.attrInput.Update(msg)
			m.createModal = modal
			return m, cmd, false
		}
	}

	switch modal.focused {

	case createEnvFieldID:
		switch key {
		case "tab", "down":
			modal.focused = createEnvFieldType
		case "backspace":
			if modal.idPos > 0 {
				modal.id = modal.id[:modal.idPos-1] + modal.id[modal.idPos:]
				modal.idPos--
			}
		case "left":
			if modal.idPos > 0 {
				modal.idPos--
			}
		case "right":
			if modal.idPos < len(modal.id) {
				modal.idPos++
			}
		case "shift+tab":
			if modal.isReady() && modal.hasAdminRole {
				modal.focused = createEnvFieldButton
			} else {
				modal.focused = createEnvFieldAttrs
			}
		default:
			if len(msg.Runes) > 0 {
				ch := string(msg.Runes)
				modal.id = modal.id[:modal.idPos] + ch + modal.id[modal.idPos:]
				modal.idPos += len(ch)
			}
		}

	case createEnvFieldType:
		switch key {
		case "tab":
			if modal.typeDropdown {
				filtered := modal.filteredTypes()
				if modal.typeCursor < len(filtered) {
					modal.typeSelected = filtered[modal.typeCursor].ID
				}
				modal.typeDropdown = false
				modal.typeFilter = ""
			}
			modal.focused = createEnvFieldAttrs
		case "shift+tab":
			modal.typeDropdown = false
			modal.typeFilter = ""
			modal.focused = createEnvFieldID
		case "down":
			if modal.typeDropdown {
				filtered := modal.filteredTypes()
				if modal.typeCursor < len(filtered)-1 {
					modal.typeCursor++
					if modal.typeCursor >= modal.typeListOffset+maxTypeDropdownItems {
						modal.typeListOffset++
					}
				}
			} else {
				modal.focused = createEnvFieldAttrs
			}
		case "up":
			if modal.typeDropdown {
				if modal.typeCursor > 0 {
					modal.typeCursor--
					if modal.typeCursor < modal.typeListOffset {
						modal.typeListOffset--
					}
				} else {
					modal.typeDropdown = false
					modal.typeFilter = ""
				}
			} else {
				modal.focused = createEnvFieldID
			}
		case "enter":
			if modal.typeDropdown {
				filtered := modal.filteredTypes()
				if modal.typeCursor < len(filtered) {
					modal.typeSelected = filtered[modal.typeCursor].ID
				}
				modal.typeDropdown = false
				modal.typeFilter = ""
			} else {
				modal.typeDropdown = true
				modal.typeCursor = 0
				modal.typeListOffset = 0
				// Position cursor on current selection
				for i, t := range modal.typeAll {
					if t.ID == modal.typeSelected {
						modal.typeCursor = i
						break
					}
				}
			}
		case "backspace":
			if modal.typeDropdown {
				if len(modal.typeFilter) > 0 {
					modal.typeFilter = modal.typeFilter[:len(modal.typeFilter)-1]
					modal.typeCursor = 0
					modal.typeListOffset = 0
				} else {
					modal.typeDropdown = false
				}
			} else if modal.typeSelected != "" {
				modal.typeDropdown = true
				modal.typeCursor = 0
				modal.typeListOffset = 0
			}
		default:
			if len(msg.Runes) > 0 {
				modal.typeFilter += string(msg.Runes)
				modal.typeCursor = 0
				modal.typeListOffset = 0
				modal.typeDropdown = true
			}
		}

	case createEnvFieldButton:
		switch key {
		case "tab", "down":
			modal.focused = createEnvFieldID
		case "shift+tab", "up":
			modal.focused = createEnvFieldAttrs
		case "enter":
			m.createModal = modal
			return m.triggerCreateSave()
		}

	case createEnvFieldAttrs:
		switch key {
		case "tab", "down":
			if modal.attrCursor < len(modal.attrs)-1 {
				modal.attrCursor++
				if modal.attrCursor >= modal.attrOffset+maxModalAttrVisible {
					modal.attrOffset++
				}
			} else {
				if modal.isReady() {
					modal.focused = createEnvFieldButton
				} else {
					modal.focused = createEnvFieldID
				}
			}
		case "shift+tab", "up":
			if modal.attrCursor > 0 {
				modal.attrCursor--
				if modal.attrCursor < modal.attrOffset {
					modal.attrOffset--
				}
			} else {
				modal.focused = createEnvFieldType
			}
		case "enter":
			if modal.attrCursor < len(modal.attrs) && !modal.attrs[modal.attrCursor].deleted {
				modal.attrEditing = true
				modal.attrEditKey = false
				modal.attrInput.SetValue(modal.attrs[modal.attrCursor].value)
				modal.attrInput.CursorEnd()
				cmd := modal.attrInput.Focus()
				m.createModal = modal
				return m, cmd, false
			}
		case "ctrl+n":
			modal.attrs = append(modal.attrs, envAttrEntry{isNew: true})
			modal.attrCursor = len(modal.attrs) - 1
			if modal.attrCursor >= modal.attrOffset+maxModalAttrVisible {
				modal.attrOffset = modal.attrCursor - maxModalAttrVisible + 1
			}
			modal.attrEditing = true
			modal.attrEditKey = true
			modal.attrInput.SetValue("")
			cmd := modal.attrInput.Focus()
			m.createModal = modal
			return m, cmd, false
		case "ctrl+d":
			if modal.attrCursor < len(modal.attrs) {
				modal.attrs = append(modal.attrs[:modal.attrCursor], modal.attrs[modal.attrCursor+1:]...)
				if modal.attrCursor >= len(modal.attrs) {
					modal.attrCursor = len(modal.attrs) - 1
				}
				if modal.attrCursor < 0 {
					modal.attrCursor = 0
				}
			}
		}
	}

	m.createModal = modal
	return m, nil, false
}

func (m envsModel) updateDeleteModal(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	modal := m.deleteModal
	key := msg.String()

	if key == "esc" {
		m.deleteModal = nil
		return m, nil, false
	}

	if modal.loading {
		return m, nil, false
	}

	confirmed := modal.input == modal.envID

	switch modal.focused {
	case envDeleteFieldInput:
		switch key {
		case "tab", "down", "enter":
			if confirmed && modal.hasAdminRole {
				modal.focused = envDeleteFieldButton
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

	case envDeleteFieldButton:
		switch key {
		case "enter", " ":
			if confirmed {
				modal.loading = true
				modal.err = nil
				envID := modal.envID
				m.deleteModal = modal
				client := m.client
				return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
					err := client.DeleteEnvironment(envID)
					return envDeletedMsg{err: err}
				}), false
			}
		case "tab", "shift+tab", "up", "down":
			modal.focused = envDeleteFieldInput
		}
	}

	m.deleteModal = modal
	return m, nil, false
}

func (m envsModel) triggerCreateSave() (envsModel, tea.Cmd, bool) {
	modal := m.createModal
	id := strings.TrimSpace(modal.id)
	if id == "" || modal.typeSelected == "" || modal.isDuplicate() {
		m.createModal = modal
		return m, nil, false
	}

	var attrs []api.EnvironmentAttribute
	for _, a := range modal.attrs {
		if !a.deleted && strings.TrimSpace(a.key) != "" {
			attrs = append(attrs, api.EnvironmentAttribute{Key: a.key, Value: a.value})
		}
	}

	modal.saving = true
	modal.err = nil
	m.createModal = modal

	client := m.client
	return m, tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			if err := client.CreateEnvironment(id, modal.typeSelected); err != nil {
				return envCreatedMsg{err: err}
			}
			for _, attr := range attrs {
				if err := client.CreateEnvironmentAttribute(id, attr); err != nil {
					return envCreatedMsg{envID: id, err: fmt.Errorf("environment created but attributes failed: %w", err)}
				}
			}
			return envCreatedMsg{envID: id}
		},
	), false
}

func (m envsModel) updateTabBar(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	switch msg.String() {
	case "up":
		m.focus = envsFocusEnvList
	case "left":
		if m.tab > 0 {
			m.tab--
		} else {
			m.focus = envsFocusEnvList
		}
	case "right":
		if m.tab < envTabCount-1 {
			m.tab++
			var cmd tea.Cmd
			switch m.tab {
			case envTabInfo:
				m, cmd = m.ensureAttrsLoaded()
			case envTabDeploys:
				m, cmd = m.ensureDepsLoaded()
			case envTabBranches:
				m, cmd = m.ensureBranchMappingsLoaded()
			}
			if cmd != nil {
				return m, cmd, false
			}
		}
	case "down", "enter":
		m.focus = envsFocusContent
		switch m.tab {
		case envTabDeploys:
			var cmd tea.Cmd
			m, cmd = m.ensureDepsLoaded()
			return m, cmd, false
		case envTabBranches:
			var cmd tea.Cmd
			m, cmd = m.ensureBranchMappingsLoaded()
			return m, cmd, false
		}
	case "i":
		m.tab = envTabInfo
		var cmd tea.Cmd
		m, cmd = m.ensureAttrsLoaded()
		return m, cmd, false
	case "d":
		m.tab = envTabDeploys
		var cmd tea.Cmd
		m, cmd = m.ensureDepsLoaded()
		return m, cmd, false
	case "b":
		m.tab = envTabBranches
		var cmd tea.Cmd
		m, cmd = m.ensureBranchMappingsLoaded()
		return m, cmd, false
	}
	return m, nil, false
}

func (m envsModel) updateContent(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	switch m.tab {
	case envTabInfo:
		return m.updateInfoContent(msg)
	case envTabDeploys:
		return m.updateDepsContent(msg)
	case envTabBranches:
		return m.updateBranchesContent(msg)
	default:
		switch msg.String() {
		case "left":
			m.focus = envsFocusEnvList
		case "up", "esc":
			m.focus = envsFocusTabBar
		}
	}
	return m, nil, false
}

func (m envsModel) updateInfoContent(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	// While editing an attribute field, handle tab (switch field), enter (commit), esc (cancel).
	if m.attrEditing {
		switch msg.String() {
		case "tab":
			// Commit current field and switch to the other.
			if m.attrEditKey {
				m.attrs[m.attrCursor].key = m.attrInput.Value()
				m.attrEditKey = false
				m.attrInput.SetValue(m.attrs[m.attrCursor].value)
			} else {
				m.attrs[m.attrCursor].value = m.attrInput.Value()
				m.attrEditKey = true
				m.attrInput.SetValue(m.attrs[m.attrCursor].key)
			}
			m.attrInput.CursorEnd()
			cmd := m.attrInput.Focus()
			return m, cmd, false
		case "enter":
			// Commit current field and exit editing.
			if m.attrEditKey {
				m.attrs[m.attrCursor].key = m.attrInput.Value()
			} else {
				m.attrs[m.attrCursor].value = m.attrInput.Value()
			}
			m.attrEditing = false
			m.attrInput.Blur()
		case "esc":
			// Cancel — discard changes to this field.
			m.attrEditing = false
			m.attrInput.Blur()
		default:
			var cmd tea.Cmd
			m.attrInput, cmd = m.attrInput.Update(msg)
			return m, cmd, false
		}
		return m, nil, false
	}

	switch m.infoFocus {
	case envInfoFocusAttrList:
		switch msg.String() {
		case "left":
			m.focus = envsFocusEnvList
		case "up":
			if m.attrCursor > 0 {
				m.attrCursor--
			} else {
				m.focus = envsFocusTabBar
			}
		case "down":
			if m.attrCursor < len(m.attrs)-1 {
				m.attrCursor++
			} else {
				m.infoFocus = envInfoFocusSaveBtn
			}
		case "enter":
			// Start editing the value of the selected attribute.
			if m.attrCursor < len(m.attrs) && !m.attrs[m.attrCursor].deleted {
				m.attrEditing = true
				m.attrEditKey = false
				m.attrInput.SetValue(m.attrs[m.attrCursor].value)
				m.attrInput.CursorEnd()
				cmd := m.attrInput.Focus()
				return m, cmd, false
			}
		case "ctrl+n":
			// Add a new empty attribute; start editing its key.
			m.attrs = append(m.attrs, envAttrEntry{isNew: true})
			m.attrCursor = len(m.attrs) - 1
			m.attrEditing = true
			m.attrEditKey = true
			m.attrInput.SetValue("")
			cmd := m.attrInput.Focus()
			return m, cmd, false
		case "ctrl+d":
			// Toggle deletion on the selected attribute.
			if m.attrCursor < len(m.attrs) {
				if m.attrs[m.attrCursor].isNew {
					m.attrs = append(m.attrs[:m.attrCursor], m.attrs[m.attrCursor+1:]...)
					if m.attrCursor >= len(m.attrs) {
						m.attrCursor = len(m.attrs) - 1
					}
					if m.attrCursor < 0 {
						m.attrCursor = 0
					}
				} else {
					m.attrs[m.attrCursor].deleted = !m.attrs[m.attrCursor].deleted
				}
			}
		case "esc":
			m.focus = envsFocusTabBar
		}

	case envInfoFocusSaveBtn:
		switch msg.String() {
		case "left":
			m.focus = envsFocusEnvList
		case "up":
			m.infoFocus = envInfoFocusAttrList
		case "right", "tab":
			m.infoFocus = envInfoFocusCancelBtn
		case "enter":
			if m.isDirty() && !m.attrSaving {
				m, cmd := m.triggerSave()
				return m, cmd, false
			}
		case "esc":
			m.focus = envsFocusTabBar
		}

	case envInfoFocusCancelBtn:
		switch msg.String() {
		case "left":
			m.focus = envsFocusEnvList
		case "up":
			m.infoFocus = envInfoFocusAttrList
		case "tab":
			m.infoFocus = envInfoFocusSaveBtn
		case "enter":
			if m.isDirty() {
				m = m.cancelEdits()
				m.infoFocus = envInfoFocusAttrList
			}
		case "esc":
			m.focus = envsFocusTabBar
		}
	}
	return m, nil, false
}

func (m envsModel) cancelEdits() envsModel {
	var kept []envAttrEntry
	for _, e := range m.attrs {
		if e.isNew {
			continue
		}
		e.deleted = false
		e.key = e.originalKey
		e.value = e.original
		kept = append(kept, e)
	}
	m.attrs = kept
	if m.attrCursor >= len(m.attrs) {
		m.attrCursor = len(m.attrs) - 1
	}
	if m.attrCursor < 0 {
		m.attrCursor = 0
	}
	return m
}

func (m envsModel) filteredDeps() []api.Deployment {
	if m.depFilter == "" {
		return m.deps
	}
	filter := strings.ToLower(m.depFilter)
	var result []api.Deployment
	for _, d := range m.deps {
		if strings.Contains(strings.ToLower(d.ProjectID), filter) {
			result = append(result, d)
		}
	}
	return result
}

func (m envsModel) filteredBranchMappings() []api.DeploymentMapping {
	if m.branchMappingsFilter == "" {
		return m.branchMappings
	}
	filter := strings.ToLower(m.branchMappingsFilter)
	var result []api.DeploymentMapping
	for _, dm := range m.branchMappings {
		if strings.Contains(strings.ToLower(dm.UpdatedBy), filter) {
			result = append(result, dm)
		}
	}
	return result
}

func (m envsModel) updateDepsContent(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	// Modal swallows all keys
	if m.depModal != nil {
		switch msg.String() {
		case "esc":
			m.depModal = nil
		case "up":
			if m.depModal.statusCursor > 0 {
				m.depModal.statusCursor--
				if m.depModal.statusCursor < m.depModal.statusOffset {
					m.depModal.statusOffset--
				}
			}
		case "down":
			if m.depModal.info != nil {
				max := len(m.depModal.info.DeploymentStatusList) - 1
				if m.depModal.statusCursor < max {
					m.depModal.statusCursor++
					if m.depModal.statusCursor >= m.depModal.statusOffset+maxStatusVisible {
						m.depModal.statusOffset++
					}
				}
			}
		}
		return m, nil, false
	}

	if m.depFilterActive {
		switch msg.String() {
		case "esc":
			m.depFilterActive = false
			m.depFilter = ""
			m.depFilterInput.SetValue("")
			m.depFilterInput.Blur()
			m.depCursor = 0
			m.depOffset = 0
		case "enter":
			m.depFilterActive = false
			m.depFilter = m.depFilterInput.Value()
			m.depFilterInput.Blur()
			m.depCursor = 0
			m.depOffset = 0
		default:
			var cmd tea.Cmd
			m.depFilterInput, cmd = m.depFilterInput.Update(msg)
			m.depFilter = m.depFilterInput.Value()
			m.depCursor = 0
			m.depOffset = 0
			return m, cmd, false
		}
		return m, nil, false
	}

	filtered := m.filteredDeps()
	switch msg.String() {
	case "left":
		m.focus = envsFocusEnvList
	case "up":
		if m.depCursor > 0 {
			m.depCursor--
			if m.depCursor < m.depOffset {
				m.depOffset--
			}
		} else {
			m.focus = envsFocusTabBar
		}
	case "down":
		if m.depCursor < len(filtered)-1 {
			m.depCursor++
		}
	case "enter":
		if m.depCursor < len(filtered) {
			d := filtered[m.depCursor]
			projectID, depID := d.ProjectID, d.ID
			fetchCmd := func() tea.Msg {
				info, err := m.client.GetDeploymentInfo(projectID, depID)
				return deploymentInfoLoadedMsg{info: info, err: err}
			}
			m.depModal = &deploymentInfoModal{loading: true, retry: tea.Batch(m.spinner.Tick, fetchCmd)}
			return m, tea.Batch(m.spinner.Tick, fetchCmd), false
		}
	case "/":
		m.depFilterActive = true
		cmd := m.depFilterInput.Focus()
		return m, cmd, false
	case "esc":
		m.focus = envsFocusTabBar
	}
	return m, nil, false
}

func (m envsModel) updateBranchesContent(msg tea.KeyMsg) (envsModel, tea.Cmd, bool) {
	if m.branchMappingsFilterActive {
		switch msg.String() {
		case "esc":
			m.branchMappingsFilterActive = false
			m.branchMappingsFilter = ""
			m.branchMappingsFilterInput.SetValue("")
			m.branchMappingsFilterInput.Blur()
			m.branchMappingsCursor = 0
			m.branchMappingsOffset = 0
		case "enter":
			m.branchMappingsFilterActive = false
			m.branchMappingsFilter = m.branchMappingsFilterInput.Value()
			m.branchMappingsFilterInput.Blur()
			m.branchMappingsCursor = 0
			m.branchMappingsOffset = 0
		default:
			var cmd tea.Cmd
			m.branchMappingsFilterInput, cmd = m.branchMappingsFilterInput.Update(msg)
			m.branchMappingsFilter = m.branchMappingsFilterInput.Value()
			m.branchMappingsCursor = 0
			m.branchMappingsOffset = 0
			return m, cmd, false
		}
		return m, nil, false
	}

	filtered := m.filteredBranchMappings()
	switch msg.String() {
	case "left":
		m.focus = envsFocusEnvList
	case "up":
		if m.branchMappingsCursor > 0 {
			m.branchMappingsCursor--
			if m.branchMappingsCursor-1 < m.branchMappingsOffset {
				m.branchMappingsOffset--
			}
		} else {
			m.focus = envsFocusTabBar
		}
	case "down":
		// row 0 is the checkbox — rows 1..N are list items
		if m.branchMappingsCursor <= len(filtered) {
			m.branchMappingsCursor++
		}
	case " ", "enter":
		if m.branchMappingsCursor == 0 {
			m.branchMappingsIncludeRelease = !m.branchMappingsIncludeRelease
			m.branchMappingsLoaded = false
			m.branchMappingsLoading = false
			var cmd tea.Cmd
			m, cmd = m.ensureBranchMappingsLoaded()
			return m, cmd, false
		}
	case "/":
		m.branchMappingsFilterActive = true
		cmd := m.branchMappingsFilterInput.Focus()
		return m, cmd, false
	case "esc":
		m.focus = envsFocusTabBar
	}
	return m, nil, false
}

func (m envsModel) triggerSave() (envsModel, tea.Cmd) {
	env := m.selectedEnv()
	if env == nil {
		return m, nil
	}
	type attrOp struct {
		attr  api.EnvironmentAttribute
		isNew bool
	}
	var toUpsert []attrOp
	var toDelete []string
	for _, e := range m.attrs {
		if e.key == "" {
			continue
		}
		if e.deleted {
			if !e.isNew {
				toDelete = append(toDelete, e.originalKey)
			}
		} else if e.isDirty() {
			toUpsert = append(toUpsert, attrOp{attr: api.EnvironmentAttribute{Key: e.key, Value: e.value}, isNew: e.isNew})
		}
	}
	m.attrSaving = true
	m.attrSaveErr = nil
	envID := env.ID
	client := m.client
	return m, tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			for _, op := range toUpsert {
				var err error
				if op.isNew {
					err = client.CreateEnvironmentAttribute(envID, op.attr)
				} else {
					err = client.UpdateEnvironmentAttribute(envID, op.attr)
				}
				if err != nil {
					return envsAttrsSavedMsg{err: err}
				}
			}
			for _, key := range toDelete {
				if err := client.DeleteEnvironmentAttribute(envID, key); err != nil {
					return envsAttrsSavedMsg{err: err}
				}
			}
			return envsAttrsSavedMsg{}
		},
	)
}

// ── view helpers ──────────────────────────────────────────────────────────────

func (m envsModel) leftPaneWidth() int {
	w := 18
	for _, e := range m.envs {
		if len(e.ID)+3 > w {
			w = len(e.ID) + 3
		}
	}
	if w > 30 {
		w = 30
	}
	return w
}

func (m envsModel) renderEnvTabBar(width int) string {
	var parts []string
	for i, label := range envTabLabels {
		if envRightTab(i) == m.tab {
			if m.focus == envsFocusTabBar {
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

func (m envsModel) buildEnvListLines(width, height int) []string {
	s := newPaneStyles(width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = s.empty
	}

	lines[0] = s.title.Render(" Environments")
	row := 1

	if m.loading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
		}
		return lines
	}
	if m.err != nil {
		if row < height {
			lines[row] = styleError.Width(width).Render(fmt.Sprintf(" %v", m.err))
		}
		return lines
	}
	if len(m.envs) == 0 {
		if row < height {
			lines[row] = s.muted.Render(" No environments found")
		}
		return lines
	}

	contentRows := height - 1
	showScroll := len(m.envs) > contentRows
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
	if end > len(m.envs) {
		end = len(m.envs)
	}

	for i := m.offset; i < end && row < height; i++ {
		label := truncate(m.envs[i].ID, width-2)
		if i == m.cursor {
			if m.focus == envsFocusEnvList {
				lines[row] = s.selected.Render(" " + label)
			} else {
				lines[row] = s.dim.Render(" " + label)
			}
		} else {
			lines[row] = s.normal.Render(" " + label)
		}
		row++
	}
	if showScroll && row < height {
		lines[row] = s.muted.Render(fmt.Sprintf(" %d-%d / %d", m.offset+1, end, len(m.envs)))
	}
	return lines
}

func (m envsModel) buildRightLines(width, height int) []string {
	s := newPaneStyles(width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = s.empty
	}
	if height < 1 {
		return lines
	}

	lines[0] = m.renderEnvTabBar(width)

	env := m.selectedEnv()
	if env == nil || height < 2 {
		return lines
	}

	row := 1
	switch m.tab {
	case envTabInfo:
		m.buildInfoLines(lines, s, width, &row, height)
	case envTabDeploys:
		m.buildDepsLines(lines, s, width, row, height)
	case envTabBranches:
		m.buildBranchesLines(lines, s, width, row, height)
	}
	return lines
}

func (m envsModel) buildInfoLines(lines []string, s paneStyles, width int, rowPtr *int, height int) {
	row := *rowPtr
	defer func() { *rowPtr = row }()

	env := m.selectedEnv()

	// ── Loading / error ────────────────────────────────────────────────────────
	if m.attrLoading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
			row++
		}
		return
	}
	if m.attrErr != nil {
		if row < height {
			lines[row] = styleError.Width(width).Render(fmt.Sprintf(" %v", m.attrErr))
			row++
		}
		return
	}
	if !m.attrLoaded {
		return
	}

	// ── Type field (always visible above attributes) ───────────────────────────
	if row < height-1 && env != nil {
		lines[row] = s.empty
		row++
	}
	if row < height-1 && env != nil {
		lines[row] = lipgloss.NewStyle().Width(width).Render(
			"  " + lipgloss.NewStyle().Foreground(colorMuted).Render(fmt.Sprintf("%-12s", "Type:")) +
				"  " + lipgloss.NewStyle().Foreground(colorWhite).Render(env.EnvironmentType),
		)
		row++
	}

	// ── Attributes section header ──────────────────────────────────────────────
	if row < height-1 {
		lines[row] = s.empty
		row++
	}
	if row < height-1 {
		lines[row] = lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Width(width).Render(" Attributes")
		row++
	}

	// ── Save error ─────────────────────────────────────────────────────────────
	if m.attrSaveErr != nil && row < height-1 {
		lines[row] = styleError.Width(width).Render(fmt.Sprintf(" Save error: %v", m.attrSaveErr))
		row++
	}

	// Bottom layout: height-2 = empty spacer, height-1 = buttons row.
	// Scrollable attrs occupy rows [row, height-3).
	contentEnd := height - 2 // exclusive upper bound for scrollable area

	// ── Column widths ──────────────────────────────────────────────────────────
	keyW := 24
	for _, e := range m.attrs {
		if len(e.key)+2 > keyW {
			keyW = len(e.key) + 2
		}
	}
	if keyW > width/2 {
		keyW = width / 2
	}
	valW := width - keyW - 4
	if valW < 5 {
		valW = 5
	}

	// Column header
	if row < contentEnd {
		lines[row] = lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(width).
			Render(fmt.Sprintf("  %-*s  %s", keyW, "KEY", "VALUE"))
		row++
	}

	// Scroll: how many attr rows fit between column header and buttons
	visibleRows := contentEnd - row
	if visibleRows < 1 {
		visibleRows = 1
	}
	attrOffset := 0
	if m.attrCursor >= attrOffset+visibleRows {
		attrOffset = m.attrCursor - visibleRows + 1
	}
	end := attrOffset + visibleRows
	if end > len(m.attrs) {
		end = len(m.attrs)
	}

	for i := attrOffset; i < end && row < contentEnd; i++ {
		e := m.attrs[i]
		isSelected := m.focus == envsFocusContent &&
			m.infoFocus == envInfoFocusAttrList &&
			i == m.attrCursor

		var line string
		switch {
		case e.deleted:
			line = lipgloss.NewStyle().Foreground(colorMuted).Width(width).
				Render(fmt.Sprintf("  %-*s  %s (deleted)", keyW, truncate(e.key, keyW), truncate(e.value, valW)))

		case isSelected && m.attrEditing:
			// Render with textinput — use visual-width-aware padding to avoid ANSI flicker.
			if m.attrEditKey {
				inputView := m.attrInput.View()
				inputVisW := lipgloss.Width(inputView)
				pad := keyW - inputVisW
				if pad < 0 {
					pad = 0
				}
				line = "  " + inputView + strings.Repeat(" ", pad) +
					"  " + lipgloss.NewStyle().Foreground(colorWhite).Render(truncate(e.value, valW))
			} else {
				line = "  " + lipgloss.NewStyle().Foreground(colorWhite).Render(fmt.Sprintf("%-*s", keyW, truncate(e.key, keyW))) +
					"  " + m.attrInput.View()
			}

		case isSelected:
			line = s.selected.Render(fmt.Sprintf("  %-*s  %s", keyW, truncate(e.key, keyW), truncate(e.value, valW)))

		case e.isDirty():
			line = lipgloss.NewStyle().Width(width).Render(
				"  " + lipgloss.NewStyle().Foreground(colorWhite).Render(fmt.Sprintf("%-*s", keyW, truncate(e.key, keyW))) +
					"  " + lipgloss.NewStyle().Foreground(colorYellow).Render(truncate(e.value, valW)),
			)

		default:
			line = s.normal.Render(fmt.Sprintf("  %-*s  %s", keyW, truncate(e.key, keyW), truncate(e.value, valW)))
		}
		lines[row] = line
		row++
	}

	// Scroll indicator — shown inside the content area if needed
	if len(m.attrs) > visibleRows && row < contentEnd {
		lines[row] = s.muted.Render(fmt.Sprintf("  %d-%d / %d", attrOffset+1, end, len(m.attrs)))
		row++
	}

	// ── Empty spacer (height-2) ────────────────────────────────────────────────
	// (already blank from initialisation)

	// ── Buttons row (height-1) ─────────────────────────────────────────────────
	if height-1 >= 0 {
		dirty := m.isDirty()
		saveFocused := m.focus == envsFocusContent && m.infoFocus == envInfoFocusSaveBtn
		cancelFocused := m.focus == envsFocusContent && m.infoFocus == envInfoFocusCancelBtn

		var saveText string
		if m.attrSaving {
			saveText = fmt.Sprintf(" %s Saving... ", m.spinner.View())
		} else {
			saveText = "  Save  "
		}

		var saveBtn, cancelBtn string
		switch {
		case saveFocused && dirty:
			saveBtn = lipgloss.NewStyle().Background(colorBlue).Foreground(colorWhite).Bold(true).Render(saveText)
		case dirty:
			saveBtn = lipgloss.NewStyle().Foreground(colorWhite).Bold(true).Render(saveText)
		default:
			saveBtn = lipgloss.NewStyle().Foreground(colorMuted).Render(saveText)
		}
		switch {
		case cancelFocused && dirty:
			cancelBtn = lipgloss.NewStyle().Background(colorBlue).Foreground(colorWhite).Bold(true).Render("  Cancel  ")
		case dirty:
			cancelBtn = lipgloss.NewStyle().Foreground(colorWhite).Bold(true).Render("  Cancel  ")
		default:
			cancelBtn = lipgloss.NewStyle().Foreground(colorMuted).Render("  Cancel  ")
		}

		btnRow := saveBtn + "  " + cancelBtn
		pad := width - lipgloss.Width(btnRow)
		if pad < 0 {
			pad = 0
		}
		lines[height-1] = strings.Repeat(" ", pad) + btnRow
	}
}

const (
	wEnvDepID         = 6
	wEnvDepProject    = 26
	wEnvDepRelease    = 7
	wEnvDepGHRun      = 11
	wEnvDepStatus     = 11
	wEnvDepConclusion = 7
	wEnvDepHappened   = 16
)

func envDepHeader() string {
	return fmt.Sprintf("  %-*s  %-*s  %-*s  %-*s  %-*s  %-*s  %s",
		wEnvDepID, "ID",
		wEnvDepProject, "PROJECT",
		wEnvDepRelease, "RELEASE",
		wEnvDepGHRun, "GH RUN ID",
		wEnvDepStatus, "STATUS",
		wEnvDepConclusion, "RESULT",
		"HAPPENED AT",
	)
}

func envDepRow(d api.Deployment) string {
	status, conclusion, happenedAt := "", "", ""
	if d.LatestStatus != nil {
		status = d.LatestStatus.Status
		conclusion = d.LatestStatus.Conclusion
		if !d.LatestStatus.HappenedAt.IsZero() {
			happenedAt = d.LatestStatus.HappenedAt.Format("2006-01-02 15:04")
		}
	}
	conclusionPadded := fmt.Sprintf("%-*s", wEnvDepConclusion, truncate(conclusion, wEnvDepConclusion))
	conclusionCell := conclusionColor(conclusionPadded)
	return fmt.Sprintf("  %-*s  %-*s  %-*s  %-*s  %-*s  %s  %s",
		wEnvDepID, truncate(d.ID, wEnvDepID),
		wEnvDepProject, truncate(d.ProjectID, wEnvDepProject),
		wEnvDepRelease, truncate(d.ReleaseID, wEnvDepRelease),
		wEnvDepGHRun, truncate(d.GHRunID, wEnvDepGHRun),
		wEnvDepStatus, truncate(status, wEnvDepStatus),
		conclusionCell,
		happenedAt,
	)
}

func (m envsModel) buildDepsLines(lines []string, s paneStyles, width int, row int, height int) {
	// Filter row
	if row < height {
		label := lipgloss.NewStyle().Foreground(colorMuted).Render("  filter: ")
		var filterContent string
		if m.depFilterActive {
			filterContent = m.depFilterInput.View()
		} else if m.depFilter != "" {
			filterContent = lipgloss.NewStyle().Foreground(colorWhite).Render(m.depFilter) +
				lipgloss.NewStyle().Foreground(colorMuted).Render("  (esc to clear)")
		} else {
			filterContent = lipgloss.NewStyle().Foreground(colorMuted).Render("/ to filter by project")
		}
		lines[row] = lipgloss.NewStyle().Width(width).Render(label + filterContent)
		row++
	}

	if m.depsLoading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf("  %s Loading...", m.spinner.View()))
		}
		return
	}
	if m.depsErr != nil {
		if row < height {
			lines[row] = styleError.Width(width).Render(fmt.Sprintf("  %v", m.depsErr))
		}
		return
	}
	if !m.depsLoaded {
		return
	}

	filtered := m.filteredDeps()
	if len(filtered) == 0 {
		if row < height {
			if m.depFilter != "" {
				lines[row] = s.muted.Render(fmt.Sprintf("  No deployments matching %q", m.depFilter))
			} else {
				lines[row] = s.muted.Render("  No deployments")
			}
		}
		return
	}

	// Column header
	if row < height {
		lines[row] = lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(width).Render(envDepHeader())
		row++
	}

	// Scrollable list
	contentRows := height - row
	showScroll := len(filtered) > contentRows
	if showScroll {
		contentRows--
	}
	if contentRows < 1 {
		contentRows = 1
	}
	if m.depCursor >= m.depOffset+contentRows {
		m.depOffset = m.depCursor - contentRows + 1
	}
	if m.depOffset < 0 {
		m.depOffset = 0
	}
	end := m.depOffset + contentRows
	if end > len(filtered) {
		end = len(filtered)
	}

	for i := m.depOffset; i < end && row < height; i++ {
		line := envDepRow(filtered[i])
		if i == m.depCursor && m.focus == envsFocusContent {
			lines[row] = s.selected.Render(line)
		} else {
			lines[row] = s.normal.Render(line)
		}
		row++
	}

	if showScroll && row < height {
		lines[row] = s.muted.Render(fmt.Sprintf("  %d-%d / %d", m.depOffset+1, end, len(filtered)))
	}
}

const (
	wBranchProject = 28
	wBranchBranch  = 22
	wBranchAuto    = 6
	wBranchUpdBy   = 20
)

func branchMappingHeader() string {
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %-*s  %s",
		wBranchProject, "PROJECT",
		wBranchBranch, "BRANCH",
		wBranchAuto, "AUTO",
		wBranchUpdBy, "UPDATED BY",
		"UPDATED AT",
	)
}

func branchMappingRow(dm api.DeploymentMapping) string {
	auto := "no"
	if dm.AutoDeploy {
		auto = "yes"
	}
	updAt := ""
	if !dm.UpdatedAt.IsZero() {
		updAt = dm.UpdatedAt.Format("2006-01-02 15:04")
	}
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %-*s  %s",
		wBranchProject, truncate(dm.ProjectID, wBranchProject),
		wBranchBranch, truncate(dm.Branch, wBranchBranch),
		wBranchAuto, auto,
		wBranchUpdBy, truncate(dm.UpdatedBy, wBranchUpdBy),
		updAt,
	)
}

func (m envsModel) buildBranchesLines(lines []string, s paneStyles, width int, row int, height int) {
	if row >= height {
		return
	}

	// Checkbox row (cursor position 0)
	checkMark := "[ ]"
	if m.branchMappingsIncludeRelease {
		checkMark = "[x]"
	}
	checkboxText := fmt.Sprintf(" %s include 'release'", checkMark)
	if m.branchMappingsCursor == 0 && m.focus == envsFocusContent {
		lines[row] = s.selected.Render(checkboxText)
	} else {
		lines[row] = lipgloss.NewStyle().Foreground(colorWhite).Width(width).Render(checkboxText)
	}
	row++

	if row >= height {
		return
	}

	if m.branchMappingsLoading {
		lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
		return
	}
	if m.branchMappingsErr != nil {
		lines[row] = styleError.Width(width).Render(fmt.Sprintf(" %v", m.branchMappingsErr))
		return
	}
	if !m.branchMappingsLoaded {
		return
	}

	// Filter row
	label := lipgloss.NewStyle().Foreground(colorMuted).Render("  filter: ")
	var filterContent string
	if m.branchMappingsFilterActive {
		filterContent = m.branchMappingsFilterInput.View()
	} else if m.branchMappingsFilter != "" {
		filterContent = lipgloss.NewStyle().Foreground(colorWhite).Render(m.branchMappingsFilter) +
			lipgloss.NewStyle().Foreground(colorMuted).Render("  (esc to clear)")
	}
	lines[row] = lipgloss.NewStyle().Width(width).Render(label + filterContent)
	row++

	if row >= height {
		return
	}

	filtered := m.filteredBranchMappings()

	if len(filtered) == 0 {
		if len(m.branchMappings) == 0 {
			lines[row] = s.muted.Render(" No deployment mappings found")
		} else {
			lines[row] = s.muted.Render(" No results for filter")
		}
		return
	}

	// Header
	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(width)
	lines[row] = headerStyle.Render(branchMappingHeader())
	row++

	contentRows := height - row
	showScroll := len(filtered) > contentRows
	if showScroll {
		contentRows--
	}
	if contentRows < 1 {
		contentRows = 1
	}

	// Cursor is offset by 1 (row 0 = checkbox), list items start at cursor=1
	listCursor := m.branchMappingsCursor - 1
	if listCursor < 0 {
		listCursor = 0
	}
	if listCursor >= m.branchMappingsOffset+contentRows {
		m.branchMappingsOffset = listCursor - contentRows + 1
	}
	if m.branchMappingsOffset < 0 {
		m.branchMappingsOffset = 0
	}

	end := m.branchMappingsOffset + contentRows
	if end > len(filtered) {
		end = len(filtered)
	}

	for i := m.branchMappingsOffset; i < end && row < height; i++ {
		line := branchMappingRow(filtered[i])
		if m.branchMappingsCursor == i+1 && m.focus == envsFocusContent {
			lines[row] = s.selected.Render(line)
		} else {
			lines[row] = s.normal.Render(line)
		}
		row++
	}

	if showScroll && row < height {
		lines[row] = s.muted.Render(fmt.Sprintf("  %d-%d / %d", m.branchMappingsOffset+1, end, len(filtered)))
	}
}

func (m envsModel) legendText() string {
	switch m.focus {
	case envsFocusEnvList:
		return "  ↑↓ navigate   → enter   ctrl+n new   ctrl+r replica   ctrl+d delete   ctrl+c quit"
	case envsFocusTabBar:
		return "  ←→ switch tab   I D B jump to tab   ↑ back to list   ↓ enter   ctrl+c quit"
	case envsFocusContent:
		if m.tab == envTabInfo {
			if m.attrEditing {
				return "  enter confirm   tab switch key/value   esc cancel"
			}
			switch m.infoFocus {
			case envInfoFocusSaveBtn, envInfoFocusCancelBtn:
				return "  ↑ back to list   ←→ switch button   enter confirm   ctrl+c quit"
			}
			return "  ↑↓ navigate   enter edit value   ctrl+n new   ctrl+d delete   ↓ save/cancel   ctrl+c quit"
		}
		if m.tab == envTabDeploys {
			if m.depModal != nil {
				return "  ↑↓ scroll status   esc close"
			}
			if m.depFilterActive {
				return "  type to filter   enter confirm   esc clear & cancel"
			}
			return "  ↑↓ navigate   enter open   / filter by project   ← back to list   ctrl+c quit"
		}
		if m.tab == envTabBranches {
			if m.branchMappingsFilterActive {
				return "  type to filter   enter confirm   esc clear & cancel"
			}
			return "  ↑↓ navigate   space toggle checkbox   / filter by updated by   ctrl+c quit"
		}
		return "  ↑ back to tabs   ctrl+c quit"
	}
	return "  ctrl+c quit"
}

// ── view ──────────────────────────────────────────────────────────────────────

func (m envsModel) createModalLegend() string {
	if m.createModal == nil {
		return ""
	}
	modal := m.createModal
	if modal.focused == createEnvFieldAttrs && modal.attrEditing {
		return "  enter confirm   tab switch key/value   esc cancel"
	}
	return "  tab next field   ↑↓ navigate   ctrl+n new attr   ctrl+d delete   esc close"
}

func (m envsModel) view(width, height int) string {
	if m.deleteModal != nil {
		legendStr := styleStatusBar.Width(width).Render("  enter confirm   esc cancel   ctrl+c quit")
		contentHeight := height - 1
		if contentHeight < 1 {
			contentHeight = 1
		}
		inner := width - 8
		if inner > 80 {
			inner = 80
		}
		modalStr := renderEnvDeleteModal(m.deleteModal, m.spinner, inner)
		placed := lipgloss.Place(width, contentHeight, lipgloss.Center, lipgloss.Center, modalStr)
		return lipgloss.JoinVertical(lipgloss.Left, placed, legendStr)
	}
	if m.createModal != nil {
		legendStr := styleStatusBar.Width(width).Render(m.createModalLegend())
		contentHeight := height - 1
		if contentHeight < 1 {
			contentHeight = 1
		}
		inner := width - 8
		if inner > 80 {
			inner = 80
		}
		modalStr := renderEnvCreateModal(m.createModal, m.spinner, inner)
		placed := lipgloss.Place(width, contentHeight, lipgloss.Center, lipgloss.Center, modalStr)
		return lipgloss.JoinVertical(lipgloss.Left, placed, legendStr)
	}

	legend := styleStatusBar.Width(width).Render(m.legendText())

	contentHeight := height - 1
	if contentHeight < 1 {
		contentHeight = 1
	}

	leftWidth := m.leftPaneWidth()
	rightWidth := width - leftWidth - 1
	if rightWidth < 20 {
		rightWidth = 20
		leftWidth = width - rightWidth - 1
	}

	leftLines := m.buildEnvListLines(leftWidth, contentHeight)
	rightLines := m.buildRightLines(rightWidth, contentHeight)

	div := lipgloss.NewStyle().Foreground(colorBar).Render("│")

	rows := make([]string, contentHeight)
	for i := 0; i < contentHeight; i++ {
		rows[i] = leftLines[i] + div + rightLines[i]
	}

	if m.depModal != nil {
		modalStr := renderDepModal(m.depModal, m.spinner, "", rightWidth-2)
		modalLines := strings.Split(modalStr, "\n")
		fgH := len(modalLines)
		startY := (contentHeight - fgH) / 2
		if startY < 0 {
			startY = 0
		}
		for i := range rows {
			if i >= startY && i < startY+fgH {
				mLine := modalLines[i-startY]
				mW := lipgloss.Width(mLine)
				if mW < rightWidth {
					mLine += lipgloss.NewStyle().Background(colorDark).Width(rightWidth - mW).Render("")
				}
				rows[i] = leftLines[i] + div + mLine
			}
		}
	}

	content := strings.Join(rows, "\n")
	return lipgloss.JoinVertical(lipgloss.Left, content, legend)
}
