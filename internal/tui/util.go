package tui

import (
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
)

// truncate shortens s to at most max visible characters, appending "…" if cut.
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}

// visualLen returns the approximate terminal display width of a string.
// Multi-byte emoji (U+1F000 and above) count as 2 columns; most others as 1.
func visualLen(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x1F000 || (r >= 0x2600 && r <= 0x27FF) {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// replaceLastSpinner replaces the most recent spinning log entry with a static one.
func replaceLastSpinner(log []workflowLogEntry, icon, text string) []workflowLogEntry {
	for i := len(log) - 1; i >= 0; i-- {
		if log[i].spinning {
			log[i] = workflowLogEntry{icon: icon, text: text}
			return log
		}
	}
	return append(log, workflowLogEntry{icon: icon, text: text})
}

// openBrowserCmd returns a Cmd that opens url in the default browser (macOS).
func openBrowserCmd(url string) tea.Cmd {
	return func() tea.Msg {
		exec.Command("open", url).Start() //nolint:errcheck
		return nil
	}
}
