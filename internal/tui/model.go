package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/kry-oss/dave-cli2/internal/auth"
	"github.com/kry-oss/dave-cli2/internal/changelog"
)

type appState int

const (
	stateChecking appState = iota // pinging to validate session
	stateLogin                    // OAuth device flow
	stateMain                     // project browser
	stateError                    // unrecoverable error (e.g. server down)
)

// shared messages
type pingResultMsg struct{ err error }
type unauthorizedMsg struct{ retry tea.Cmd }
type sessionReadyMsg struct{}
type versionCheckResultMsg struct{ latestVersion string }
type versionCheckTickMsg struct{}
type sigtermMsg struct{}

// Model is the root Bubble Tea model.
type Model struct {
	state         appState
	width         int
	height        int
	client        *api.Client
	login         loginModel
	main          mainModel
	err           error
	reAuth        *reAuthModal
	exitDialog    *exitDialogModel
	errDialog     *errDialogMsg // non-nil when an API error dialog is visible
	changelog     *changelogModal
	version       string
	latestVersion string // non-empty and != version when an update is available
}

func New(client *api.Client, version string) Model {
	return Model{
		client:  client,
		state:   stateChecking,
		login:   newLoginModel(client),
		main:    newMainModel(client),
		version: version,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		pingCmd(m.client),
		checkVersionCmd(m.version),
		tea.Tick(time.Hour, func(t time.Time) tea.Msg { return versionCheckTickMsg{} }),
		listenSigtermCmd(),
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case errDialogMsg:
		m.errDialog = &msg
		return m, nil

	case sigtermMsg:
		return m, tea.Quit

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			if m.exitDialog != nil {
				// Already showing — toggle focused button on ctrl+c, or just ignore.
				return m, nil
			}
			m.exitDialog = &exitDialogModel{focused: 0}
			return m, nil
		}
		if m.exitDialog != nil {
			switch msg.String() {
			case "left", "right", "tab", "shift+tab":
				m.exitDialog.focused = 1 - m.exitDialog.focused
			case "enter", " ":
				if m.exitDialog.focused == 1 {
					deleteSession()
				}
				return m, tea.Quit
			case "esc":
				m.exitDialog = nil
			}
			return m, nil
		}
		if msg.String() == "esc" && m.errDialog != nil {
			m.errDialog = nil
			return m, nil
		}

	case versionCheckTickMsg:
		return m, checkVersionCmd(m.version)

	case versionCheckResultMsg:
		if msg.latestVersion != "" && strings.TrimPrefix(msg.latestVersion, "v") != strings.TrimPrefix(m.version, "v") {
			m.latestVersion = msg.latestVersion
		}
		return m, nil

	case pingResultMsg:
		if msg.err != nil {
			var unauth api.ErrUnauthorized
			if errors.As(msg.err, &unauth) {
				m.state = stateLogin
				m.login = newLoginModel(m.client)
				return m, m.login.init()
			}
			// Any other error (500, network failure, etc.) — show it directly
			m.state = stateError
			m.err = msg.err
			return m, nil
		}
		m.state = stateMain
		m.changelog = checkChangelog(m.version)
		return m, m.main.init()

	case unauthorizedMsg:
		if m.reAuth == nil {
			m.reAuth = newReAuthModal(m.client)
		}
		if msg.retry != nil {
			m.reAuth.retry = msg.retry
		}
		return m, nil

	case sessionReadyMsg:
		if m.reAuth != nil {
			// Re-auth after 401: stay where we were, fire any retry cmd.
			retry := m.reAuth.retry
			m.reAuth = nil
			return m, retry
		}
		// Initial login: build a fresh main model.
		m.state = stateMain
		m.main = newMainModel(m.client)
		m.changelog = checkChangelog(m.version)
		return m, m.main.init()

	case changelogDismissMsg:
		m.changelog = nil
		return m, nil
	}

	// Delegate to re-auth modal when active
	if m.reAuth != nil {
		var cmd tea.Cmd
		m.reAuth, cmd = m.reAuth.update(msg)
		return m, cmd
	}

	// Changelog modal intercepts key input only; other messages (API results,
	// spinner ticks, etc.) fall through so the main model keeps loading.
	if m.changelog != nil {
		if _, ok := msg.(tea.KeyMsg); ok {
			var cmd tea.Cmd
			m.changelog, cmd = m.changelog.update(msg)
			return m, cmd
		}
	}

	// Delegate to active sub-model
	switch m.state {
	case stateLogin:
		var cmd tea.Cmd
		m.login, cmd = m.login.update(msg)
		return m, cmd
	case stateMain:
		var cmd tea.Cmd
		m.main, cmd = m.main.update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) View() string {
	if m.exitDialog != nil {
		modalW := 48
		if m.width < 56 {
			modalW = m.width - 8
		}
		if modalW < 32 {
			modalW = 32
		}
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			m.exitDialog.render(modalW))
	}

	if m.errDialog != nil {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			renderErrDialog(m.errDialog.err, m.width))
	}

	if m.reAuth != nil {
		modalW := 56
		if m.width < 64 {
			modalW = m.width - 8
		}
		if modalW < 32 {
			modalW = 32
		}
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			m.reAuth.render(modalW))
	}

	if m.changelog != nil {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			m.changelog.render(m.width, m.height))
	}

	switch m.state {
	case stateChecking:
		return lipgloss.Place(m.width, m.height,
			lipgloss.Center, lipgloss.Center,
			styleInfo.Render("Connecting to DAVE..."),
		)
	case stateLogin:
		return m.login.view(m.width, m.height)
	case stateMain:
		if m.latestVersion != "" && m.latestVersion != m.version {
			updateBar := styleUpdateBar.Width(m.width).Render(
				fmt.Sprintf("  Update available! Run: brew upgrade dave  (%s → %s)", m.version, m.latestVersion),
			)
			return lipgloss.JoinVertical(lipgloss.Left, m.main.view(m.width, m.height-1), updateBar)
		}
		return m.main.view(m.width, m.height)
	case stateError:
		msg := styleError.Render("Error: "+m.err.Error()) +
			"\n\n" + styleInfo.Render("Press ctrl+c to quit.")
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
	}
	return ""
}

// unauthorizedCmd returns a cmd that emits unauthorizedMsg when err is ErrUnauthorized.
func unauthorizedCmd(err error) tea.Cmd {
	return unauthorizedRetryCmd(err, nil)
}

// unauthorizedRetryCmd is like unauthorizedCmd but also stores a retry cmd that
// will be executed after the user successfully re-authenticates.
func unauthorizedRetryCmd(err error, retry tea.Cmd) tea.Cmd {
	if err == nil {
		return nil
	}
	var e api.ErrUnauthorized
	if errors.As(err, &e) {
		return func() tea.Msg { return unauthorizedMsg{retry: retry} }
	}
	return nil
}

func pingCmd(client *api.Client) tea.Cmd {
	return func() tea.Msg {
		err := client.Ping()
		return pingResultMsg{err: err}
	}
}

func listenSigtermCmd() tea.Cmd {
	return func() tea.Msg {
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGTERM)
		<-c
		return sigtermMsg{}
	}
}

// checkChangelog returns a changelogModal if there are entries newer than the
// last version the user acknowledged, or nil if nothing to show.
func checkChangelog(version string) *changelogModal {
	lastSeen := auth.GetLastSeenVersion()
	if version == "dev" {
		// In dev builds show the splash only when no state file exists yet,
		// so deleting ~/.dave/changelog_state.json lets you test it once.
		if lastSeen != "" {
			return nil
		}
		entries := changelog.Load()
		if len(entries) == 0 {
			return nil
		}
		return newChangelogModal(entries, version)
	}
	entries := changelog.NewerThan(changelog.Load(), lastSeen)
	if len(entries) == 0 {
		return nil
	}
	return newChangelogModal(entries, version)
}

func checkVersionCmd(current string) tea.Cmd {
	return func() tea.Msg {
		if current == "dev" {
			return versionCheckResultMsg{}
		}
		httpClient := &http.Client{Timeout: 5 * time.Second}
		resp, err := httpClient.Get("https://api.github.com/repos/kry-oss/dave-cli2/releases/latest")
		if err != nil || resp.StatusCode != http.StatusOK {
			return versionCheckResultMsg{}
		}
		defer resp.Body.Close()
		var release struct {
			TagName string `json:"tag_name"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
			return versionCheckResultMsg{}
		}
		return versionCheckResultMsg{latestVersion: release.TagName}
	}
}
