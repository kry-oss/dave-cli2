package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

type deploymentsFocus int

const (
	deploymentsFocusEnvs deploymentsFocus = iota
	deploymentsFocusDeployments
)

type depModalFocus int

const (
	depModalFocusList  depModalFocus = iota // status list (default)
	depModalFocusGHRun                      // GH Run link button
)

type deploymentInfoModal struct {
	loading      bool
	err          error
	info         *api.DeploymentInfo
	statusCursor int
	statusOffset int
	focus        depModalFocus
	retry        tea.Cmd
}

type deploymentsModel struct {
	client      *api.Client
	projectRepo string

	// environment pane
	envs       []string
	envCursor  int
	envOffset  int
	envLoading bool
	envErr     error

	// deployments pane
	deployments []api.Deployment
	depCursor   int
	depOffset   int
	depLoading  bool
	depErr      error
	loadedEnv   string

	// modal
	modal *deploymentInfoModal

	focus   deploymentsFocus
	spinner spinner.Model
}

type environmentsLoadedMsg struct {
	envs []string
	err  error
}

type deploymentsLoadedMsg struct {
	env         string
	deployments []api.Deployment
	err         error
}

type deploymentInfoLoadedMsg struct {
	info *api.DeploymentInfo
	err  error
}

func (m *deploymentsModel) isSpinning() bool {
	return m.envLoading || m.depLoading || (m.modal != nil && m.modal.loading)
}

func newDeploymentsModel(client *api.Client, projectRepo string) deploymentsModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	return deploymentsModel{
		client:      client,
		projectRepo: projectRepo,
		focus:       deploymentsFocusEnvs,
		spinner:     s,
	}
}

func (m *deploymentsModel) load() tea.Cmd {
	m.envLoading = true
	return tea.Batch(
		m.spinner.Tick,
		func() tea.Msg {
			envs, err := m.client.ListEnvironments()
			if err != nil {
				return environmentsLoadedMsg{err: err}
			}
			ids := make([]string, len(envs))
			for i, e := range envs {
				ids[i] = e.ID
			}
			return environmentsLoadedMsg{envs: sortEnvironments(ids)}
		},
	)
}

func (m deploymentsModel) fetchDeployments(projectID, env string) tea.Cmd {
	return func() tea.Msg {
		deps, err := m.client.ListDeployments(projectID, env, 25)
		return deploymentsLoadedMsg{env: env, deployments: deps, err: err}
	}
}

func (m deploymentsModel) update(projectID string, msg tea.Msg) (deploymentsModel, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case environmentsLoadedMsg:
		m.envLoading = false
		if cmd := unauthorizedCmd(msg.err); cmd != nil {
			return m, cmd, false
		}
		if msg.err != nil {
			return m, showErrCmd(msg.err), false
		}
		m.envs = msg.envs
		if len(m.envs) > 0 {
			m.depLoading = true
			m.loadedEnv = m.envs[0]
			return m, m.fetchDeployments(projectID, m.envs[0]), false
		}
		return m, nil, false

	case deploymentsLoadedMsg:
		m.depLoading = false
		if msg.err != nil {
			if cmd := unauthorizedCmd(msg.err); cmd != nil {
				return m, cmd, false
			}
			return m, showErrCmd(msg.err), false
		} else {
			m.deployments = msg.deployments
			m.depOffset = 0
			m.depCursor = 0
			m.loadedEnv = msg.env
		}
		return m, nil, false

	case deploymentInfoLoadedMsg:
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

	case spinner.TickMsg:
		if m.envLoading || m.depLoading || (m.modal != nil && m.modal.loading) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd, false
		}

	case tea.KeyMsg:
		// Modal swallows all keys
		if m.modal != nil {
			ghRunAvailable := m.modal.info != nil && m.modal.info.Deployment.GHRunID != "" && m.projectRepo != ""
			switch msg.String() {
			case "esc":
				m.modal = nil
			case "left":
				if ghRunAvailable {
					m.modal.focus = depModalFocusGHRun
				}
			case "right":
				m.modal.focus = depModalFocusList
			case "up":
				if m.modal.focus != depModalFocusGHRun && m.modal.statusCursor > 0 {
					m.modal.statusCursor--
					if m.modal.statusCursor < m.modal.statusOffset {
						m.modal.statusOffset--
					}
				}
			case "down":
				if m.modal.focus != depModalFocusGHRun && m.modal.info != nil {
					max := len(m.modal.info.DeploymentStatusList) - 1
					if m.modal.statusCursor < max {
						m.modal.statusCursor++
						if m.modal.statusCursor >= m.modal.statusOffset+maxStatusVisible {
							m.modal.statusOffset++
						}
					}
				}
			case "enter":
				if m.modal.focus == depModalFocusGHRun && ghRunAvailable {
					url := ghBaseURL + m.projectRepo + "/actions/runs/" + m.modal.info.Deployment.GHRunID
					return m, openBrowserCmd(url), false
				}
			}
			return m, nil, false
		}
		switch m.focus {
		case deploymentsFocusEnvs:
			switch msg.String() {
			case "up":
				if m.envCursor == 0 {
					return m, nil, true // back to tab bar
				}
				m.envCursor--
				if m.envCursor < m.envOffset {
					m.envOffset--
				}
			case "down":
				if m.envCursor < len(m.envs)-1 {
					m.envCursor++
				}
			case "enter", "right":
				if len(m.envs) > 0 {
					env := m.envs[m.envCursor]
					m.focus = deploymentsFocusDeployments
					m.depLoading = true
					m.depCursor = 0
					m.depOffset = 0
					return m, m.fetchDeployments(projectID, env), false
				}
			case "tab":
				if len(m.envs) > 0 {
					m.focus = deploymentsFocusDeployments
				}
			}

		case deploymentsFocusDeployments:
			switch msg.String() {
			case "up":
				if m.depCursor > 0 {
					m.depCursor--
					if m.depCursor < m.depOffset {
						m.depOffset--
					}
				} else {
					return m, nil, true // back to tab bar
				}
			case "down":
				if m.depCursor < len(m.deployments)-1 {
					m.depCursor++
				}
			case "enter":
				if len(m.deployments) > 0 {
					d := m.deployments[m.depCursor]
					fetchCmd := func() tea.Msg {
						info, err := m.client.GetDeploymentInfo(projectID, d.ID)
						return deploymentInfoLoadedMsg{info: info, err: err}
					}
					m.modal = &deploymentInfoModal{loading: true, retry: tea.Batch(m.spinner.Tick, fetchCmd)}
					return m, tea.Batch(m.spinner.Tick, fetchCmd), false
				}
			case "left", "esc":
				m.focus = deploymentsFocusEnvs
			}
		}
	}

	return m, nil, false
}

// sortEnvironments moves prod and prod-fr to the top, preserving relative order of the rest.
func sortEnvironments(envs []string) []string {
	priority := []string{"prod", "prod-fr"}
	top := make([]string, 0, len(priority))
	rest := make([]string, 0, len(envs))
	for _, e := range envs {
		isPriority := false
		for _, p := range priority {
			if e == p {
				isPriority = true
				break
			}
		}
		if isPriority {
			top = append(top, e)
		} else {
			rest = append(rest, e)
		}
	}
	return append(top, rest...)
}

func (m deploymentsModel) envPaneWidth() int {
	w := 15
	for _, e := range m.envs {
		if len(e)+3 > w {
			w = len(e) + 3
		}
	}
	if w > 30 {
		w = 30
	}
	return w
}

func (m *deploymentsModel) view(width, height int) string {
	leftWidth := m.envPaneWidth()
	rightWidth := width - leftWidth - 1
	if rightWidth < 10 {
		rightWidth = 10
		leftWidth = width - rightWidth - 1
	}

	leftLines := m.buildEnvLines(leftWidth, height)
	rightLines := m.buildDeploymentLines(rightWidth, height)

	div := lipgloss.NewStyle().Foreground(colorBar).Render("│")

	rows := make([]string, height)
	for i := 0; i < height; i++ {
		rows[i] = leftLines[i] + div + rightLines[i]
	}

	if m.modal != nil {
		modalStr := m.renderDeploymentModal(rightWidth - 2)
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

func (m *deploymentsModel) buildEnvLines(width, height int) []string {
	s := newPaneStyles(width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = s.empty
	}

	lines[0] = s.title.Render(" Environments")
	row := 1

	if m.envLoading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
			row++
		}
	} else if m.envErr != nil {
		if row < height {
			lines[row] = styleError.Width(width).Render(fmt.Sprintf(" %v", m.envErr))
			row++
		}
	} else if len(m.envs) == 0 {
		if row < height {
			lines[row] = s.muted.Render(" No environments")
			row++
		}
	} else {
		contentRows := height - 1
		showScroll := len(m.envs) > contentRows
		if showScroll {
			contentRows--
		}
		if contentRows < 1 {
			contentRows = 1
		}

		if m.envCursor >= m.envOffset+contentRows {
			m.envOffset = m.envCursor - contentRows + 1
		}
		if m.envOffset < 0 {
			m.envOffset = 0
		}

		end := m.envOffset + contentRows
		if end > len(m.envs) {
			end = len(m.envs)
		}

		for i := m.envOffset; i < end && row < height; i++ {
			label := truncate(m.envs[i], width-1)
			if i == m.envCursor {
				if m.focus == deploymentsFocusEnvs {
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
			lines[row] = s.muted.Render(fmt.Sprintf(" %d-%d / %d", m.envOffset+1, end, len(m.envs)))
			row++
		}
	}

	return lines
}

const maxStatusVisible = 8

const (
	wDepID         = 6
	wDepRelease    = 9
	wDepGHRun      = 12
	wDepStatus     = 10
	wDepConclusion = 10
	wDepCreated    = 16
)

func conclusionColor(conclusion string) string {
	switch strings.ToUpper(strings.TrimSpace(conclusion)) {
	case "SUCCESS":
		return fgGreen + conclusion + fgReset
	case "FAILURE", "ERROR":
		return fgRed + conclusion + fgReset
	default:
		return conclusion
	}
}

func deploymentRow(d api.Deployment, repo string) string {
	relID := d.ReleaseID
	if len(relID) > wDepRelease {
		relID = relID[:wDepRelease]
	}
	depID := d.ID
	if len(depID) > wDepID {
		depID = depID[:wDepID]
	}

	ghRunText := fmt.Sprintf("%-*s", wDepGHRun, truncate(d.GHRunID, wDepGHRun))
	ghRunCell := ghRunText
	if repo != "" && d.GHRunID != "" {
		ghRunCell = osc8Link(ghRunText, ghBaseURL+repo+"/actions/runs/"+d.GHRunID)
	}

	status := ""
	conclusion := ""
	happenedAt := ""
	if d.LatestStatus != nil {
		status = truncate(d.LatestStatus.Status, wDepStatus)
		conclusion = d.LatestStatus.Conclusion
		if !d.LatestStatus.HappenedAt.IsZero() {
			happenedAt = d.LatestStatus.HappenedAt.Format("2006-01-02 15:04")
		}
	}

	// Pad conclusion to fixed width before colouring so row width stays stable
	conclusionPadded := fmt.Sprintf("%-*s", wDepConclusion, truncate(conclusion, wDepConclusion))
	conclusionCell := conclusionColor(conclusionPadded)

	return fmt.Sprintf(" %-*s  %-*s  %s  %-*s  %s  %s",
		wDepID, depID,
		wDepRelease, relID,
		ghRunCell,
		wDepStatus, status,
		conclusionCell,
		happenedAt,
	)
}

func deploymentHeader() string {
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %-*s  %-*s  %s",
		wDepID, "ID",
		wDepRelease, "RELEASE",
		wDepGHRun, "GH RUN ID",
		wDepStatus, "STATUS",
		wDepConclusion, "CONCLUSION",
		"HAPPENED AT",
	)
}

func (m deploymentsModel) buildDeploymentLines(width, height int) []string {
	s := newPaneStyles(width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = s.empty
	}

	titleText := " Deployments"
	if m.loadedEnv != "" {
		titleText += "  " + m.loadedEnv
	}
	lines[0] = s.title.Render(truncate(titleText, width-1))
	row := 1

	if m.depLoading {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %s Loading...", m.spinner.View()))
			row++
		}
	} else if m.depErr != nil {
		if row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" Error: %v", m.depErr))
			row++
		}
	} else if len(m.deployments) == 0 {
		if row < height {
			lines[row] = s.muted.Render(" No deployments")
			row++
		}
	} else {
		headerStyle := lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(width)
		lines[row] = headerStyle.Render(deploymentHeader())
		row++

		contentRows := height - 2
		showScroll := len(m.deployments) > contentRows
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
		if end > len(m.deployments) {
			end = len(m.deployments)
		}

		for i := m.depOffset; i < end && row < height; i++ {
			line := deploymentRow(m.deployments[i], m.projectRepo)
			if i == m.depCursor && m.focus == deploymentsFocusDeployments {
				lines[row] = s.selected.Render(line)
			} else {
				lines[row] = s.normal.Render(line)
			}
			row++
		}

		if showScroll && row < height {
			lines[row] = s.muted.Render(fmt.Sprintf(" %d-%d / %d", m.depOffset+1, end, len(m.deployments)))
			row++
		}
	}

	return lines
}

// renderDeploymentModal renders a split-pane modal:
// left = deployment details + commits, right = status history (scrollable).
//
// Background consistency rule: all inline text uses raw ANSI fg sequences only
// (never \033[0m full resets) so that the outer lipgloss Width() background
// remains intact across the whole line.
func (m *deploymentsModel) renderDeploymentModal(width int) string {
	return renderDepModal(m.modal, m.spinner, m.projectRepo, width)
}

func renderDepModal(modal *deploymentInfoModal, sp spinner.Model, projectRepo string, width int) string {
	inner := width - 4 // border (1 each side) + padding (1 each side)

	bg := colorDark

	// Right status pane is fixed width; left gets the rest.
	statusW := 32
	if statusW > inner*2/5 {
		statusW = inner * 2 / 5
	}
	leftW := inner - statusW - 1 // 1 col for divider

	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	fullLeft := lipgloss.NewStyle().Background(bg).Width(leftW)
	fullRight := lipgloss.NewStyle().Background(bg).Width(statusW)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(inner)

	emptyLeft := fullLeft.Render("")
	emptyRight := fullRight.Render("")

	// mLink creates an OSC 8 hyperlink with explicit bgDark so the link text
	// never shows terminal-default background after a preceding lipgloss reset.
	mLink := func(text, url string) string {
		colored := bgDark + fgCyan + text + fgReset
		return fmt.Sprintf("\033]8;;%s\033\\%s\033]8;;\033\\", url, colored)
	}

	// leftRow renders a label+value pair padded to leftW with dark background.
	// Uses raw ANSI only — no nested lipgloss Render() — so no spurious resets.
	leftRow := func(label, value string) string {
		raw := fgMuted + fmt.Sprintf("%-14s", label+":") + fgWhite + truncate(value, leftW-14) + fgReset
		return fullLeft.Render(raw)
	}

	var (
		leftLines  []string
		rightLines []string
		bodyLines  []string
	)

	blank := fullLine.Render("")

	if modal.loading {
		bodyLines = append(bodyLines, blank)
		bodyLines = append(bodyLines, fullLine.Render(fmt.Sprintf(" %s Loading...", sp.View())))
		bodyLines = append(bodyLines, blank)
	} else if modal.err != nil {
		bodyLines = append(bodyLines, blank)
		bodyLines = append(bodyLines, fullLine.Render(fmt.Sprintf(" Error: %v", modal.err)))
		bodyLines = append(bodyLines, blank)
	} else if modal.info != nil {
		d := modal.info.Deployment

		// ── Left pane: DEPLOYMENT + COMMITS ──────────────────────────────────
		leftLines = append(leftLines, fullLeft.Render(fgBlue+"DEPLOYMENT"+fgReset))
		leftLines = append(leftLines, leftRow("Environment", d.EnvironmentID))
		leftLines = append(leftLines, leftRow("Release", d.ReleaseID))
		leftLines = append(leftLines, leftRow("Created", d.CreatedAt.Format("2006-01-02 15:04:05")))
		if d.GHRunID != "" {
			ghValueW := leftW - 14
			ghTrunc := truncate(d.GHRunID, ghValueW)
			ghPad := ghValueW - len(ghTrunc)
			if ghPad < 0 {
				ghPad = 0
			}
			if modal.focus == depModalFocusGHRun {
				leftLines = append(leftLines, bgDark+fgMuted+fmt.Sprintf("%-14s", "GH Run:")+
					bgBlue+fgWhite+ghTrunc+strings.Repeat(" ", ghPad)+bgDark+fgReset)
			} else if projectRepo != "" {
				ghLink := mLink(ghTrunc, ghBaseURL+projectRepo+"/actions/runs/"+d.GHRunID)
				leftLines = append(leftLines, fullLeft.Render(fgMuted+fmt.Sprintf("%-14s", "GH Run:")+fgReset+ghLink))
			} else {
				leftLines = append(leftLines, leftRow("GH Run", d.GHRunID))
			}
		}

		if modal.info.Commits != nil && len(modal.info.Commits.Commits) > 0 {
			leftLines = append(leftLines, emptyLeft)
			leftLines = append(leftLines, fullLeft.Render(fgBlue+"COMMITS"+fgReset))
			for _, c := range modal.info.Commits.Commits {
				shaText := c.ShortSHA
				if projectRepo != "" && c.SHA != "" {
					shaText = mLink(c.ShortSHA, ghBaseURL+projectRepo+"/commit/"+c.SHA)
				}
				dateStr := c.Author.Date
				if len(dateStr) > 10 {
					dateStr = dateStr[:10] // YYYY-MM-DD
				}
				authorStr := truncate(c.Author.Name, 12)
				// Remaining width for message: sha(7) + 2 + author + 2 + date(10) + 2
				msgAvail := leftW - 7 - 2 - len(authorStr) - 2 - len(dateStr) - 2
				if msgAvail < 5 {
					msgAvail = 5
				}
				msgStr := truncate(strings.SplitN(c.Message, "\n", 2)[0], msgAvail)
				line := shaText + "  " + fgMuted + authorStr + "  " + dateStr + "  " + fgWhite + msgStr + fgReset
				leftLines = append(leftLines, fullLeft.Render(line))
			}
		}

		// ── Right pane: STATUS HISTORY ────────────────────────────────────────
		statuses := modal.info.DeploymentStatusList
		rightLines = append(rightLines, fullRight.Render(fgBlue+"STATUS HISTORY"+fgReset))

		end := modal.statusOffset + maxStatusVisible
		if end > len(statuses) {
			end = len(statuses)
		}
		for i, st := range statuses[modal.statusOffset:end] {
			idx := modal.statusOffset + i
			ts := ""
			if !st.HappenedAt.IsZero() {
				ts = st.HappenedAt.Format("15:04:05")
			}
			// Compute visible width of content so we can pad to statusW manually.
			conclText := ""
			conclANSI := ""
			switch strings.ToUpper(strings.TrimSpace(st.Conclusion)) {
			case "SUCCESS":
				conclText = " " + truncate(st.Conclusion, 8)
				conclANSI = " " + fgGreen + truncate(st.Conclusion, 8) + fgReset
			case "FAILURE", "ERROR":
				conclText = " " + truncate(st.Conclusion, 8)
				conclANSI = " " + fgRed + truncate(st.Conclusion, 8) + fgReset
			}
			visibleW := 10 + 1 + len(ts) + len(conclText)
			padW := statusW - visibleW
			if padW < 0 {
				padW = 0
			}
			pad := strings.Repeat(" ", padW)

			var rawLine string
			if idx == modal.statusCursor {
				// Selected: full blue bg across the entire row.
				// bgBlue covers text; bgDark covers right-side padding.
				rawLine = bgDark + bgBlue + fgWhite +
					fmt.Sprintf("%-10s", st.Status) + " " + ts + conclText +
					bgDark + pad + fgReset
			} else {
				rawLine = bgDark + fgWhite + fmt.Sprintf("%-10s", st.Status) +
					fgMuted + " " + ts + fgReset + conclANSI + pad
			}
			rightLines = append(rightLines, rawLine)
		}
		if len(statuses) > maxStatusVisible {
			rightLines = append(rightLines, fullRight.Render(fgMuted+fmt.Sprintf("%d-%d / %d ↑↓", modal.statusOffset+1, end, len(statuses))+fgReset))
		}

		// ── Zip left + divider + right ────────────────────────────────────────
		div := lipgloss.NewStyle().Foreground(colorBar).Background(colorDark).Render("│")
		maxH := len(leftLines)
		if len(rightLines) > maxH {
			maxH = len(rightLines)
		}
		for i := 0; i < maxH; i++ {
			l, r := emptyLeft, emptyRight
			if i < len(leftLines) {
				l = leftLines[i]
			}
			if i < len(rightLines) {
				r = rightLines[i]
			}
			bodyLines = append(bodyLines, l+div+r)
		}
	}

	// Footer: hints right-aligned using raw padding (no nested Render).
	const footerText = "← GH Run   enter open in browser   esc to close"
	padW := inner - len(footerText)
	if padW < 0 {
		padW = 0
	}
	footer := strings.Repeat(" ", padW) + fgMuted + footerText + fgReset

	// Assemble: title bar (full width, blue) → blank → content → blank → footer
	titleID := ""
	if modal != nil && modal.info != nil {
		titleID = modal.info.Deployment.ID
	}
	allLines := []string{
		titleBar.Render(" Deployment: " + titleID),
		blank,
	}
	allLines = append(allLines, bodyLines...)
	allLines = append(allLines, blank, fullLine.Render(footer))

	body := strings.Join(allLines, "\n")

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlue).
		Background(bg).
		Padding(1, 1).
		Width(width).
		Render(body)
}
