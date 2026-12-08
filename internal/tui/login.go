package tui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/kry-oss/dave-cli2/internal/auth"
)

type loginPhase int

const (
	loginPhaseInitiating loginPhase = iota
	loginPhaseWaiting
	loginPhaseError
)

type loginModel struct {
	client          *api.Client
	phase           loginPhase
	spinner         spinner.Model
	deviceSessionID string
	userCode        string
	verifyURL       string
	pollInterval    int
	pollErrors      int
	codeCopied      bool
	err             error
}

// messages
type deviceLoginStartedMsg struct {
	resp *api.OAuthDeviceLoginResponse
	err  error
}

type oauthPollMsg struct {
	resp *api.OAuthSessionResponse
	err  error
}

func newLoginModel(client *api.Client) loginModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	return loginModel{
		client:  client,
		phase:   loginPhaseInitiating,
		spinner: s,
	}
}

func (m loginModel) init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		startDeviceLoginCmd(m.client),
	)
}

func (m loginModel) update(msg tea.Msg) (loginModel, tea.Cmd) {
	switch msg := msg.(type) {
	case deviceLoginStartedMsg:
		if msg.err != nil {
			m.phase = loginPhaseError
			m.err = msg.err
			return m, nil
		}
		m.phase = loginPhaseWaiting
		m.deviceSessionID = msg.resp.DeviceSessionID
		m.userCode = msg.resp.UserCode
		m.verifyURL = msg.resp.VerificationURI
		m.pollInterval = msg.resp.Interval
		if m.pollInterval <= 0 {
			m.pollInterval = 5
		}
		m.codeCopied = copyToClipboard(m.userCode)
		return m, pollOAuthCmd(m.client, m.deviceSessionID, m.pollInterval)

	case tea.KeyMsg:
		if m.phase == loginPhaseWaiting {
			if msg.String() == "enter" || msg.String() == " " {
				openBrowser(m.verifyURL)
			}
		}

	case oauthPollMsg:
		if msg.err != nil {
			m.pollErrors++
			if m.pollErrors >= 3 {
				m.phase = loginPhaseError
				m.err = msg.err
				return m, nil
			}
			// Transient error — keep trying
			return m, pollOAuthCmd(m.client, m.deviceSessionID, m.pollInterval)
		}
		m.pollErrors = 0
		if msg.resp.Status == "OK" {
			if err := auth.SaveSessionID(msg.resp.DeviceSessionID); err != nil {
				m.phase = loginPhaseError
				m.err = err
				return m, nil
			}
			return m, func() tea.Msg { return sessionReadyMsg{} }
		}
		// Not ready yet — keep polling
		return m, pollOAuthCmd(m.client, m.deviceSessionID, m.pollInterval)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m loginModel) renderBody() string {
	switch m.phase {
	case loginPhaseInitiating:
		return fmt.Sprintf("%s Starting login...", m.spinner.View())

	case loginPhaseWaiting:
		codeHint := ""
		if m.codeCopied {
			codeHint = styleInfo.Render(" (copied to clipboard)")
		}
		urlButton := styleURL.Render("[ " + m.verifyURL + " ]")
		return fmt.Sprintf(
			"Press enter to open in browser:\n\n  %s\n\nEnter the code:\n\n  %s%s\n\n%s Waiting for authorization...",
			urlButton,
			styleCode.Render(m.userCode),
			codeHint,
			m.spinner.View(),
		)

	case loginPhaseError:
		return styleError.Render(fmt.Sprintf("Login failed: %v", m.err)) +
			"\n\n" + styleInfo.Render("Press ctrl+c to quit.")
	}
	return ""
}

func (m loginModel) view(width, height int) string {
	box := styleLoginBox.Render(
		styleTitle.Render("DAVE") + "\n\n" + m.renderBody(),
	)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func startDeviceLoginCmd(client *api.Client) tea.Cmd {
	return func() tea.Msg {
		resp, err := client.OAuthDeviceLogin()
		return deviceLoginStartedMsg{resp: resp, err: err}
	}
}

func pollOAuthCmd(client *api.Client, sessionID string, intervalSecs int) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(time.Duration(intervalSecs) * time.Second)
		resp, err := client.GetOAuthSession(sessionID)
		return oauthPollMsg{resp: resp, err: err}
	}
}

// copyToClipboard writes text to the system clipboard using pbcopy (macOS)
// or xclip/xsel (Linux) directly, which works reliably in Terminal.app.
func copyToClipboard(text string) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "linux":
		if _, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		} else if _, err := exec.LookPath("xsel"); err == nil {
			cmd = exec.Command("xsel", "--clipboard", "--input")
		} else {
			return false
		}
	default:
		return false
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run() == nil
}

// openBrowser opens url in the default browser (fire and forget).
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		return
	}
	_ = cmd.Start()
}
