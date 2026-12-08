package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/kry-oss/dave-cli2/internal/auth"
	"github.com/spf13/cobra"
)

// Execute is the CLI entry point. Returns the exit code.
func Execute(client *api.Client, version string) int {
	// Start version check in the background.
	var (
		wg            sync.WaitGroup
		latestVersion string
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		latestVersion = fetchLatestVersion(version)
	}()

	root := newRootCmd(client, version)

	err := root.Execute()

	// After command completes, print update banner to stderr if newer version found.
	wg.Wait()
	if latestVersion != "" && strings.TrimPrefix(latestVersion, "v") != strings.TrimPrefix(version, "v") {
		fmt.Fprintf(os.Stderr, "\nUpdate available: %s → %s  Run: brew upgrade kry-oss/tap/dave\n", version, latestVersion)
	}

	if err != nil {
		// Cobra already printed the error; just return the right code.
		if isAuthError(err) {
			return ExitAuth
		}
		return ExitError
	}
	return ExitOK
}

func newRootCmd(client *api.Client, version string) *cobra.Command {
	root := &cobra.Command{
		Use:           "dave",
		Short:         "DAVE deployment CLI",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Skip auth for auth sub-commands that handle it themselves.
			if cmd.Annotations["skipAuth"] == "true" {
				return nil
			}
			return ensureAuth(client)
		},
	}

	root.PersistentFlags().BoolVarP(&jsonMode, "json", "j", false, "Output as JSON")

	root.AddCommand(
		newAuthCmd(client),
		newProjectsCmd(client),
		newEnvironmentsCmd(client),
		newReleasesCmd(client),
		newDeploymentsCmd(client),
		newMappingsCmd(client),
		newBuildCmd(client),
	)

	return root
}

// ensureAuth pings the API and, on 401, runs the OAuth device flow.
func ensureAuth(client *api.Client) error {
	err := client.Ping()
	if err == nil {
		return nil
	}
	if _, ok := err.(api.ErrUnauthorized); !ok {
		return fmt.Errorf("cannot reach DAVE: %w", err)
	}
	// Not authenticated — run device flow.
	fmt.Fprintln(os.Stderr, "Not authenticated. Starting login...")
	return runDeviceFlow(client)
}

func runDeviceFlow(client *api.Client) error {
	resp, err := client.OAuthDeviceLogin()
	if err != nil {
		return fmt.Errorf("start OAuth: %w", err)
	}

	fmt.Fprintf(os.Stderr, "\nOpen this URL in your browser and enter the code:\n\n  %s\n  Code: %s\n\n",
		resp.VerificationURI, resp.UserCode)

	// Poll for session.
	interval := time.Duration(resp.Interval) * time.Second
	if interval < 2*time.Second {
		interval = 2 * time.Second
	}
	deadline := resp.Expires.Time
	if deadline.IsZero() {
		deadline = time.Now().Add(5 * time.Minute)
	}

	for time.Now().Before(deadline) {
		time.Sleep(interval)
		session, err := client.GetOAuthSession(resp.DeviceSessionID)
		if err != nil {
			continue
		}
		switch session.Status {
		case "OK":
			if err := auth.SaveSessionID(resp.DeviceSessionID); err != nil {
				return fmt.Errorf("save session: %w", err)
			}
			fmt.Fprintln(os.Stderr, "Logged in successfully.")
			return nil
		case "expired_token":
			return fmt.Errorf("login expired")
		}
	}
	return fmt.Errorf("login timed out")
}

func isAuthError(err error) bool {
	_, ok := err.(api.ErrUnauthorized)
	return ok
}

// fetchLatestVersion calls the GitHub releases API and returns the tag name of
// the latest release, or "" on any error.
func fetchLatestVersion(current string) string {
	if current == "dev" {
		return ""
	}
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get("https://api.github.com/repos/kry-oss/dave-cli2/releases/latest")
	if err != nil || resp.StatusCode != http.StatusOK {
		return ""
	}
	defer resp.Body.Close()
	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return ""
	}
	return release.TagName
}
