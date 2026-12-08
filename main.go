package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/kry-oss/dave-cli2/internal/cli"
	"github.com/kry-oss/dave-cli2/internal/config"
	"github.com/kry-oss/dave-cli2/internal/tui"
)

var version = "dev" // overridden by GoReleaser: -X main.version={{.Version}}

func main() {
	cfg := config.Load()
	client := api.NewClient(cfg)

	// CLI mode: any argument other than bare --help/-h triggers CLI dispatch.
	if len(os.Args) > 1 {
		os.Exit(cli.Execute(client, version))
	}

	// TUI mode: no arguments.
	p := tea.NewProgram(
		tui.New(client, version),
		tea.WithAltScreen(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
