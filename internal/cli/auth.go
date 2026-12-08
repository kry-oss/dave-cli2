package cli

import (
	"fmt"
	"os"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/kry-oss/dave-cli2/internal/auth"
	"github.com/spf13/cobra"
)

func newAuthCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage authentication",
	}
	cmd.AddCommand(
		newAuthLoginCmd(client),
		newAuthStatusCmd(client),
		newAuthLogoutCmd(),
	)
	return cmd
}

func newAuthLoginCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:         "login",
		Short:       "Log in via browser (OAuth device flow)",
		Annotations: map[string]string{"skipAuth": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDeviceFlow(client)
		},
	}
}

func newAuthStatusCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:         "status",
		Short:       "Show current authentication status",
		Annotations: map[string]string{"skipAuth": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			err := client.Ping()
			if err != nil {
				if _, ok := err.(api.ErrUnauthorized); ok {
					fmt.Fprintln(os.Stderr, "Not authenticated. Run: dave auth login")
					os.Exit(ExitAuth)
				}
				return fmt.Errorf("ping: %w", err)
			}

			session, err := client.GetSession()
			if err != nil {
				return fmt.Errorf("get session: %w", err)
			}

			if jsonMode {
				return printJSON(session)
			}
			fmt.Printf("Logged in as %s (%s)\n", session.FullName, session.Email)
			if len(session.Roles) > 0 {
				fmt.Printf("Roles: %v\n", session.Roles)
			}
			return nil
		},
	}
}

func newAuthLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "logout",
		Short:       "Remove the stored session",
		Annotations: map[string]string{"skipAuth": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := auth.SaveSessionID(""); err != nil {
				return fmt.Errorf("clear session: %w", err)
			}
			fmt.Println("Logged out.")
			return nil
		},
	}
}
