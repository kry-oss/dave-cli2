package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

type releasesFocus int

const (
	releasesFocusBranches releasesFocus = iota
	releasesFocusReleases
)

type releasesModel struct {
	client      *api.Client
	projectRepo string // e.g. "my-service" — used to build GitHub URLs

	// branch pane
	branches      []string
	branchCursor  int
	branchOffset  int
	branchLoading bool
	branchErr     error

	// release pane
	releases       []api.Release
	releaseCursor  int
	releaseOffset  int
	releaseLoading bool
	releaseErr     error
	loadedBranch   string

	// modal
	modal *releaseInfoModal

	focus   releasesFocus
	spinner spinner.Model
}

type checkboxItem struct {
	envID          string
	checked        bool
	isInterpolated bool
}

type modalFocus int

const (
	modalFocusGHRun  modalFocus = iota // GH Actions run link button
	modalFocusSHA                      // commit SHA link button
	modalFocusList                     // deployment checkbox list
	modalFocusButton                   // Deploy Now button
)

type releaseDeployPhase int

const (
	releaseDeployIdle    releaseDeployPhase = iota
	releaseDeployRunning                    // deployments in flight / pending
	releaseDeployDone                       // all envs processed
)

type releaseInfoModal struct {
	branch          string // release branch, used to filter mappings
	loading         bool
	err             error
	info            *api.ReleaseInfo
	mappingsLoading bool
	mappingsErr     error
	mappings        []checkboxItem
	mappingCursor   int
	focus           modalFocus
	retry           tea.Cmd

	// Deploy workflow
	deployPhase   releaseDeployPhase
	deployLog     []workflowLogEntry
	deployPending []string // envIDs still waiting to be fired
}

type releaseDeploymentResultMsg struct {
	envID string
	err   error
}

type branchesLoadedMsg struct {
	branches []string
	err      error
}

type releasesLoadedMsg struct {
	branch   string
	releases []api.Release
	err      error
}

type releaseInfoLoadedMsg struct {
	info *api.ReleaseInfo
	err  error
}

type releaseMappingsLoadedMsg struct {
	branch   string
	mappings []api.DeploymentMapping
	err      error
}

func (m *releasesModel) isSpinning() bool {
	return m.branchLoading || m.releaseLoading ||
		(m.modal != nil && (m.modal.loading || m.modal.mappingsLoading || m.modal.deployPhase == releaseDeployRunning))
}

func newReleasesModel(client *api.Client, projectRepo string) releasesModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	return releasesModel{
		client:      client,
		projectRepo: projectRepo,
		focus:       releasesFocusBranches,
		spinner:     s,
	}
}

func (m *releasesModel) load(projectID string) tea.Cmd {
	m.branchLoading = true
	return tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			branches, err := m.client.ListActiveBranches(projectID)
			return branchesLoadedMsg{branches: branches, err: err}
		},
	)
}

func (m releasesModel) update(projectID string, msg tea.Msg) (releasesModel, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case branchesLoadedMsg:
		m.branchLoading = false
		if cmd := unauthorizedCmd(msg.err); cmd != nil {
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		m.branches = sortBranches(msg.branches)
		if len(m.branches) > 0 {
			m.releaseLoading = true
			m.loadedBranch = m.branches[0]
			return m, m.fetchReleases(projectID, m.branches[0]), false
		}
		return m, nil, false

	case releasesLoadedMsg:
		m.releaseLoading = false
		if msg.err != nil {
			if cmd := unauthorizedCmd(msg.err); cmd != nil {
				return m, cmd, false
			}
			return m, showErrCmd(msg.err), false
		} else {
			m.releases = msg.releases
			m.releaseOffset = 0
			m.releaseCursor = 0
			m.loadedBranch = msg.branch
		}
		return m, nil, false

	case releaseInfoLoadedMsg:
		if m.modal != nil {
			if cmd := unauthorizedRetryCmd(msg.err, m.modal.retry); cmd != nil {
				m.modal = nil
				return m, cmd, false
			}
			m.modal.loading = false
			if msg.err != nil {
				return m, showErrCmd(msg.err), false
			}
			m.modal.info = msg.info
		}
		return m, nil, false

	case releaseMappingsLoadedMsg:
		if m.modal != nil {
			if cmd := unauthorizedRetryCmd(msg.err, m.modal.retry); cmd != nil {
				m.modal = nil
				return m, cmd, false
			}
			m.modal.mappingsLoading = false
			if msg.err != nil {
				return m, showErrCmd(msg.err), false
			}
			items := make([]checkboxItem, 0, len(msg.mappings))
			for _, dm := range msg.mappings {
				if dm.Branch == msg.branch {
					items = append(items, checkboxItem{
						envID:          dm.EnvironmentID,
						checked:        dm.AutoDeploy,
						isInterpolated: dm.IsInterpolated,
					})
				}
			}
			m.modal.mappings = items
		}
		return m, nil, false

	case releaseDeploymentResultMsg:
		if m.modal == nil || m.modal.deployPhase != releaseDeployRunning {
			return m, nil, false
		}
		if msg.err != nil {
			m.modal.deployLog = replaceLastSpinner(m.modal.deployLog, "❌", msg.envID+": "+msg.err.Error())
		} else {
			m.modal.deployLog = replaceLastSpinner(m.modal.deployLog, "✅", msg.envID)
		}
		if len(m.modal.deployPending) > 0 {
			next := m.modal.deployPending[0]
			m.modal.deployPending = m.modal.deployPending[1:]
			m.modal.deployLog = append(m.modal.deployLog, workflowLogEntry{spinning: true, text: next})
			return m, releaseDeployCmd(m.client, projectID, m.modal.info.Release.ID, next), false
		}
		m.modal.deployPhase = releaseDeployDone
		succeeded, failed := 0, 0
		for _, e := range m.modal.deployLog {
			if e.icon == "✅" {
				succeeded++
			} else if e.icon == "❌" {
				failed++
			}
		}
		m.modal.deployLog = append(m.modal.deployLog, workflowLogEntry{text: fmt.Sprintf("Done — %d succeeded, %d failed.", succeeded, failed)})
		return m, nil, false

	case spinner.TickMsg:
		if m.branchLoading || m.releaseLoading || (m.modal != nil && (m.modal.loading || m.modal.mappingsLoading || m.modal.deployPhase == releaseDeployRunning)) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd, false
		}

	case tea.KeyMsg:
		// Modal swallows all keys
		if m.modal != nil {
			ghRunAvailable := m.modal.info != nil && m.modal.info.Release.GHRunID() != "" && m.projectRepo != ""
			shaAvailable := m.modal.info != nil && m.modal.info.Commit.SHA != "" && m.projectRepo != ""

			switch msg.String() {
			case "esc":
				m.modal = nil
			case "up":
				if m.modal.deployPhase != releaseDeployIdle {
					break
				}
				switch m.modal.focus {
				case modalFocusSHA:
					if ghRunAvailable {
						m.modal.focus = modalFocusGHRun
					}
				case modalFocusList:
					if m.modal.mappingCursor > 0 {
						m.modal.mappingCursor--
					} else if shaAvailable {
						m.modal.focus = modalFocusSHA
					} else if ghRunAvailable {
						m.modal.focus = modalFocusGHRun
					}
				case modalFocusButton:
					m.modal.focus = modalFocusList
				}
			case "down":
				if m.modal.deployPhase != releaseDeployIdle {
					break
				}
				switch m.modal.focus {
				case modalFocusGHRun:
					if shaAvailable {
						m.modal.focus = modalFocusSHA
					} else if len(m.modal.mappings) > 0 {
						m.modal.focus = modalFocusList
					}
				case modalFocusSHA:
					if len(m.modal.mappings) > 0 {
						m.modal.focus = modalFocusList
					}
				case modalFocusList:
					if m.modal.mappingCursor < len(m.modal.mappings)-1 {
						m.modal.mappingCursor++
					}
				}
			case "right":
				if m.modal.deployPhase == releaseDeployIdle && m.modal.focus == modalFocusList && len(m.modal.mappings) > 0 {
					m.modal.focus = modalFocusButton
				}
			case "left":
				if m.modal.deployPhase == releaseDeployIdle && m.modal.focus == modalFocusButton {
					m.modal.focus = modalFocusList
				}
			case " ":
				if m.modal.deployPhase == releaseDeployIdle && m.modal.focus == modalFocusList && len(m.modal.mappings) > 0 {
					m.modal.mappings[m.modal.mappingCursor].checked = !m.modal.mappings[m.modal.mappingCursor].checked
				}
			case "enter":
				switch m.modal.focus {
				case modalFocusGHRun:
					if ghRunAvailable {
						ghRunID := m.modal.info.Release.GHRunID()
						return m, openBrowserCmd(ghBaseURL + m.projectRepo + "/actions/runs/" + ghRunID), false
					}
				case modalFocusSHA:
					if shaAvailable {
						return m, openBrowserCmd(ghBaseURL + m.projectRepo + "/commit/" + m.modal.info.Commit.SHA), false
					}
				case modalFocusButton:
					if m.modal.deployPhase == releaseDeployIdle {
						var envIDs []string
						for _, item := range m.modal.mappings {
							if item.checked {
								envIDs = append(envIDs, item.envID)
							}
						}
						if len(envIDs) == 0 {
							break
						}
						m.modal.deployPhase = releaseDeployRunning
						m.modal.deployLog = []workflowLogEntry{{spinning: true, text: envIDs[0]}}
						m.modal.deployPending = envIDs[1:]
						return m, tea.Batch(
							m.spinner.Tick,
							releaseDeployCmd(m.client, projectID, m.modal.info.Release.ID, envIDs[0]),
						), false
					}
				}
			}
			return m, nil, false
		}
		switch m.focus {
		case releasesFocusBranches:
			switch msg.String() {
			case "up":
				if m.branchCursor == 0 {
					return m, nil, true // back to tab bar
				}
				m.branchCursor--
				if m.branchCursor < m.branchOffset {
					m.branchOffset--
				}
			case "down":
				if m.branchCursor < len(m.branches)-1 {
					m.branchCursor++
				}
			case "enter", "right":
				if len(m.branches) > 0 {
					branch := m.branches[m.branchCursor]
					m.focus = releasesFocusReleases
					m.releaseLoading = true
					m.releaseCursor = 0
					m.releaseOffset = 0
					return m, m.fetchReleases(projectID, branch), false
				}
			case "tab":
				if len(m.branches) > 0 {
					m.focus = releasesFocusReleases
				}
			}

		case releasesFocusReleases:
			switch msg.String() {
			case "up":
				if m.releaseCursor > 0 {
					m.releaseCursor--
					if m.releaseCursor < m.releaseOffset {
						m.releaseOffset--
					}
				} else {
					return m, nil, true // back to tab bar
				}
			case "down":
				if m.releaseCursor < len(m.releases)-1 {
					m.releaseCursor++
				}
			case "enter":
				if len(m.releases) > 0 {
					r := m.releases[m.releaseCursor]
					fetchInfo := func() tea.Msg {
						info, err := m.client.GetReleaseInfo(projectID, r.ID)
						return releaseInfoLoadedMsg{info: info, err: err}
					}
					fetchMappings := func() tea.Msg {
						mappings, err := m.client.ListInterpolatedDeploymentMappings(projectID)
						return releaseMappingsLoadedMsg{branch: r.Branch, mappings: mappings, err: err}
					}
					retryCmd := tea.Batch(m.spinner.Tick, fetchInfo, fetchMappings)
					m.modal = &releaseInfoModal{loading: true, mappingsLoading: true, branch: r.Branch, retry: retryCmd}
					return m, retryCmd, false
				}
			case "left", "esc":
				m.focus = releasesFocusBranches
			}
		}
	}

	return m, nil, false
}

func (m releasesModel) fetchReleases(projectID, branch string) tea.Cmd {
	return func() tea.Msg {
		releases, err := m.client.ListReleases(projectID, branch, 25)
		return releasesLoadedMsg{branch: branch, releases: releases, err: err}
	}
}

// branchPaneWidth returns the width needed for the branch pane:
// widest branch + 3 chars padding, capped at 30, minimum 15.
func (m releasesModel) branchPaneWidth() int {
	w := 15
	for _, b := range m.branches {
		if len(b)+3 > w {
			w = len(b) + 3
		}
	}
	if w > 30 {
		w = 30
	}
	return w
}

// view renders the split pane by building each side as a fixed []string of
// exactly `height` lines, then zipping them together. This guarantees no overflow.
func (m *releasesModel) view(width, height int) string {
	leftWidth := m.branchPaneWidth()
	rightWidth := width - leftWidth - 1 // 1 col for divider
	if rightWidth < 10 {
		rightWidth = 10
		leftWidth = width - rightWidth - 1
	}

	leftLines := m.buildBranchLines(leftWidth, height)
	rightLines := m.buildReleaseLines(rightWidth, height)

	div := lipgloss.NewStyle().Foreground(colorBar).Render("│")

	rows := make([]string, height)
	for i := 0; i < height; i++ {
		rows[i] = leftLines[i] + div + rightLines[i]
	}

	if m.modal != nil {
		// Size the modal to fit exactly in the right pane so the left pane
		// (branches) remains fully visible — no ANSI slicing needed.
		// renderModal(w) renders a box whose total width = w + 2 (border).
		// To get total = rightWidth we pass rightWidth - 2.
		modalStr := m.renderModal(rightWidth - 2)
		modalLines := strings.Split(modalStr, "\n")
		fgH := len(modalLines)

		startY := (height - fgH) / 2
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

	return strings.Join(rows, "\n")
}

// paneStyles holds row styles with no padding so Width == rendered width exactly.
type paneStyles struct {
	title    lipgloss.Style
	selected lipgloss.Style
	dim      lipgloss.Style
	normal   lipgloss.Style
	muted    lipgloss.Style
	empty    string
}

func newPaneStyles(width int) paneStyles {
	return paneStyles{
		title:    lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Width(width),
		selected: lipgloss.NewStyle().Background(colorBlue).Foreground(colorWhite).Bold(true).Width(width),
		dim:      lipgloss.NewStyle().Foreground(colorMuted).Width(width),
		normal:   lipgloss.NewStyle().Foreground(colorWhite).Width(width),
		muted:    lipgloss.NewStyle().Foreground(colorMuted).Width(width),
		empty:    strings.Repeat(" ", width),
	}
}

// buildBranchLines returns exactly `height` styled strings, one per terminal row.
func (m *releasesModel) buildBranchLines(width, height int) []string {
	s := newPaneStyles(width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = s.empty
	}

	lines[0] = s.title.Render(" Branches")
	row := 1

	if m.branchLoading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
			row++
		}
	} else if m.branchErr != nil {
		if row < height {
			lines[row] = styleError.Width(width).Render(fmt.Sprintf(" %v", m.branchErr))
			row++
		}
	} else if len(m.branches) == 0 {
		if row < height {
			lines[row] = s.muted.Render(" No active branches")
			row++
		}
	} else {
		contentRows := height - 1
		showScroll := len(m.branches) > contentRows
		if showScroll {
			contentRows--
		}
		if contentRows < 1 {
			contentRows = 1
		}

		if m.branchCursor >= m.branchOffset+contentRows {
			m.branchOffset = m.branchCursor - contentRows + 1
		}
		if m.branchOffset < 0 {
			m.branchOffset = 0
		}

		end := m.branchOffset + contentRows
		if end > len(m.branches) {
			end = len(m.branches)
		}

		for i := m.branchOffset; i < end && row < height; i++ {
			label := truncate(m.branches[i], width-1)
			if i == m.branchCursor {
				if m.focus == releasesFocusBranches {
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
			lines[row] = s.muted.Render(fmt.Sprintf(" %d-%d / %d", m.branchOffset+1, end, len(m.branches)))
			row++
		}
	}

	return lines
}

// osc8Link wraps text in an OSC 8 terminal hyperlink with cyan colouring.
// Uses raw ANSI foreground-only sequences so the outer row background is preserved.
// Terminals that don't support OSC 8 render the plain text unchanged.
func osc8Link(text, url string) string {
	colored := fgCyan + text + fgReset
	return fmt.Sprintf("\033]8;;%s\033\\%s\033]8;;\033\\", url, colored)
}

const (
	ghBaseURL = "https://github.com/webbhalsa/"
	wVersion  = 16
	wID       = 9
	wCommit   = 8
	wGHRun    = 10
)

// releaseRow formats one release into fixed-width columns with clickable links.
func releaseRow(r api.Release, repo string) string {
	sha := r.CommitSHA
	if len(sha) > 7 {
		sha = sha[:7]
	}
	ghRunID := r.GHRunID()

	relID := r.ID
	if len(relID) > wID {
		relID = relID[:wID]
	}

	// Pad visible text to column width BEFORE wrapping in OSC 8 — otherwise
	// fmt.Sprintf counts the escape bytes and the columns shift completely.
	commitText := fmt.Sprintf("%-*s", wCommit, sha)
	ghRunText := fmt.Sprintf("%-*s", wGHRun, truncate(ghRunID, wGHRun))

	commitCell := commitText
	ghRunCell := ghRunText
	if repo != "" && r.CommitSHA != "" {
		commitCell = osc8Link(commitText, ghBaseURL+repo+"/commit/"+r.CommitSHA)
	}
	if repo != "" && ghRunID != "" {
		ghRunCell = osc8Link(ghRunText, ghBaseURL+repo+"/actions/runs/"+ghRunID)
	}

	return fmt.Sprintf(" %-*s  %-*s  %s  %s  %s",
		wVersion, truncate(r.Version, wVersion),
		wID, relID,
		commitCell,
		ghRunCell,
		r.CreatedAt.Format("2006-01-02 15:04"),
	)
}

func releaseHeader() string {
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %-*s  %s",
		wVersion, "VERSION",
		wID, "ID",
		wCommit, "COMMIT",
		wGHRun, "GH RUN ID",
		"CREATED AT",
	)
}

// buildReleaseLines returns exactly `height` styled strings, one per terminal row.
func (m releasesModel) buildReleaseLines(width, height int) []string {
	s := newPaneStyles(width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = s.empty
	}

	titleText := " Releases"
	if m.loadedBranch != "" {
		titleText += "  " + m.loadedBranch
	}
	lines[0] = s.title.Render(truncate(titleText, width-1))
	row := 1

	if m.releaseLoading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
			row++
		}
	} else if m.releaseErr != nil {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" Error: %v", m.releaseErr))
			row++
		}
	} else if len(m.releases) == 0 {
		if row < height {
			lines[row] = s.muted.Render(" No releases")
			row++
		}
	} else {
		// Header row
		headerStyle := lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(width)
		lines[row] = headerStyle.Render(releaseHeader())
		row++

		// height - 1 (title) - 1 (header) = content rows
		contentRows := height - 2
		showScroll := len(m.releases) > contentRows
		if showScroll {
			contentRows--
		}
		if contentRows < 1 {
			contentRows = 1
		}

		if m.releaseCursor >= m.releaseOffset+contentRows {
			m.releaseOffset = m.releaseCursor - contentRows + 1
		}
		if m.releaseOffset < 0 {
			m.releaseOffset = 0
		}

		end := m.releaseOffset + contentRows
		if end > len(m.releases) {
			end = len(m.releases)
		}

		for i := m.releaseOffset; i < end && row < height; i++ {
			line := releaseRow(m.releases[i], m.projectRepo)
			if i == m.releaseCursor && m.focus == releasesFocusReleases {
				lines[row] = s.selected.Render(line)
			} else {
				lines[row] = s.normal.Render(line)
			}
			row++
		}

		if showScroll && row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %d-%d / %d", m.releaseOffset+1, end, len(m.releases)))
			row++
		}
	}

	return lines
}

func (m *releasesModel) renderModal(width int) string {
	inner := width - 4 // border (1 each side) + padding (1 each side)

	bg := colorDark
	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(inner)

	// mRow renders a label+value pair with raw ANSI (no nested lipgloss Render).
	mRow := func(label, value string) string {
		raw := fgMuted + fmt.Sprintf("%-14s", label+":") + fgWhite + truncate(value, inner-14) + fgReset
		return fullLine.Render(raw)
	}

	// mLink wraps text in an OSC 8 hyperlink, injecting bgDark so the link
	// text doesn't show terminal-default bg after a preceding lipgloss reset.
	mLink := func(text, url string) string {
		colored := bgDark + fgCyan + text + fgReset
		return fmt.Sprintf("\033]8;;%s\033\\%s\033]8;;\033\\", url, colored)
	}

	// renderLinkRow renders a label+value row that is a navigable button.
	// When focused it highlights with bgBlue; otherwise shows an OSC 8 link.
	const linkLabelW = 14
	renderLinkRow := func(label, text, url string, focused bool) string {
		valueW := inner - linkLabelW
		if valueW < 1 {
			valueW = 1
		}
		valueTrunc := truncate(text, valueW)
		pad := valueW - len(valueTrunc)
		if pad < 0 {
			pad = 0
		}
		labelPart := fgMuted + fmt.Sprintf("%-*s", linkLabelW, label+":")
		if focused {
			return bgDark + labelPart + bgBlue + fgWhite + valueTrunc + strings.Repeat(" ", pad) + bgDark + fgReset
		}
		var valuePart string
		if url != "" {
			valuePart = mLink(valueTrunc, url)
		} else {
			valuePart = fgWhite + valueTrunc + fgReset
		}
		return fullLine.Render(labelPart + fgReset + valuePart)
	}

	wrapMsg := func(msg string, maxW int) []string {
		var out []string
		for _, paragraph := range strings.Split(msg, "\n") {
			for len(paragraph) > maxW {
				out = append(out, paragraph[:maxW])
				paragraph = paragraph[maxW:]
			}
			out = append(out, paragraph)
		}
		return out
	}

	var lines []string
	blank := fullLine.Render("")

	if m.modal.loading {
		lines = append(lines, blank)
		lines = append(lines, fullLine.Render(fmt.Sprintf(" %s Loading...", m.spinner.View())))
		lines = append(lines, blank)
	} else if m.modal.err != nil {
		lines = append(lines, blank)
		lines = append(lines, fullLine.Render(fmt.Sprintf(" Error: %v", m.modal.err)))
		lines = append(lines, blank)
	} else if m.modal.info != nil {
		r := m.modal.info.Release
		c := m.modal.info.Commit

		lines = append(lines, titleBar.Render(" Release: "+r.ID))
		lines = append(lines, blank)

		lines = append(lines, fullLine.Render(fgBlue+"RELEASE"+fgReset))
		lines = append(lines, mRow("Created", r.CreatedAt.Format("2006-01-02 15:04:05")))
		ghRunID := r.GHRunID()
		if ghRunID != "" {
			ghURL := ""
			if m.projectRepo != "" {
				ghURL = ghBaseURL + m.projectRepo + "/actions/runs/" + ghRunID
			}
			lines = append(lines, renderLinkRow("GH Run", ghRunID, ghURL, m.modal.focus == modalFocusGHRun))
		}
		lines = append(lines, blank)

		lines = append(lines, fullLine.Render(fgBlue+"COMMIT"+fgReset))
		shaURL := ""
		if m.projectRepo != "" && c.SHA != "" {
			shaURL = ghBaseURL + m.projectRepo + "/commit/" + c.SHA
		}
		lines = append(lines, renderLinkRow("SHA", c.ShortSHA, shaURL, m.modal.focus == modalFocusSHA))
		lines = append(lines, mRow("Author", c.Author.Name))
		if c.Author.Date != "" {
			lines = append(lines, mRow("Date", c.Author.Date))
		}

		msgW := inner - 14
		msgLines := wrapMsg(c.Message, msgW)
		indent := strings.Repeat(" ", 14)
		for i, ml := range msgLines {
			if i == 0 {
				lines = append(lines, fullLine.Render(fgMuted+fmt.Sprintf("%-14s", "Message:")+fgWhite+ml+fgReset))
			} else {
				lines = append(lines, fullLine.Render(indent+fgWhite+ml+fgReset))
			}
		}
	}

	// Divider + deployment mapping checkboxes
	lines = append(lines, fullLine.Render(strings.Repeat("─", inner)))
	lines = append(lines, blank)

	if m.modal != nil && m.modal.deployPhase != releaseDeployIdle {
		// ── Deploy progress log ───────────────────────────────────────────────
		lines = append(lines, fullLine.Render(fgBlue+"Deploying release:"+fgReset))
		for _, entry := range m.modal.deployLog {
			var icon string
			if entry.spinning {
				icon = m.spinner.View()
			} else {
				icon = entry.icon
			}
			lines = append(lines, fullLine.Render("  "+icon+" "+fgWhite+entry.text+fgReset))
		}
		lines = append(lines, blank)
	} else if m.modal != nil && (m.modal.mappingsLoading || m.modal.mappingsErr != nil || len(m.modal.mappings) > 0) {
		// ── Checkbox + Deploy button ──────────────────────────────────────────
		lines = append(lines, fullLine.Render(fgBlue+"Environments to deploy to:"+fgReset))
		if m.modal.mappingsLoading {
			lines = append(lines, fullLine.Render(fmt.Sprintf(" %s Loading...", m.spinner.View())))
		} else if m.modal.mappingsErr != nil {
			lines = append(lines, fullLine.Render(fgRed+fmt.Sprintf(" %v", m.modal.mappingsErr)+fgReset))
		} else {
			maxItemW := 0
			for _, item := range m.modal.mappings {
				label := item.envID
				if item.isInterpolated {
					label += " (interpolated)"
				}
				if w := 5 + len(label); w > maxItemW {
					maxItemW = w
				}
			}

			// Button rendered in raw ANSI — no lipgloss — so no spurious resets.
			const btnText = " Deploy now! "
			const btnW = len(btnText)
			var btnPart string
			if m.modal.focus == modalFocusButton {
				btnPart = bgBlue + fgWhite + btnText + bgDark + fgReset
			} else {
				btnPart = bgDark + fgMuted + btnText + fgReset
			}

			for i, item := range m.modal.mappings {
				box := "[ ]"
				if item.checked {
					box = "[x]"
				}
				label := item.envID
				if item.isInterpolated {
					label += " (interpolated)"
				}
				text := fmt.Sprintf(" %s %s", box, label)
				focused := i == m.modal.mappingCursor && m.modal.focus == modalFocusList

				var itemBg string
				if focused {
					itemBg = bgBlue
				} else {
					itemBg = bgDark
				}
				itemPart := itemBg + fgWhite + fmt.Sprintf("%-*s", maxItemW, text)

				if i == 0 {
					spacerW := inner - maxItemW - btnW
					if spacerW < 0 {
						spacerW = 0
					}
					spacer := bgDark + strings.Repeat(" ", spacerW)
					lines = append(lines, itemPart+spacer+btnPart)
				} else {
					padW := inner - maxItemW
					if padW < 0 {
						padW = 0
					}
					lines = append(lines, itemPart+bgDark+strings.Repeat(" ", padW)+fgReset)
				}
			}
		}
		lines = append(lines, blank)
	}

	// Footer: hints right-aligned with raw padding.
	const footerText = "enter open in browser   esc to close"
	footerPad := inner - len(footerText)
	if footerPad < 0 {
		footerPad = 0
	}
	lines = append(lines, fullLine.Render(strings.Repeat(" ", footerPad)+fgMuted+footerText+fgReset))

	body := strings.Join(lines, "\n")

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlue).
		Background(bg).
		Padding(1, 1).
		Width(width).
		Render(body)
}

func releaseDeployCmd(client *api.Client, projectID, releaseID, envID string) tea.Cmd {
	return func() tea.Msg {
		err := client.CreateDeployment(projectID, api.CreateDeploymentRequest{
			EnvironmentID: envID,
			ReleaseID:     releaseID,
		})
		return releaseDeploymentResultMsg{envID: envID, err: err}
	}
}

func sortBranches(branches []string) []string {
	sorted := make([]string, 0, len(branches))
	for _, b := range branches {
		if b == "release" {
			sorted = append([]string{b}, sorted...)
		} else {
			sorted = append(sorted, b)
		}
	}
	return sorted
}
