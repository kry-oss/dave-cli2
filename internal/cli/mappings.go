package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/spf13/cobra"
)

func newMappingsCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mappings",
		Short: "Manage deployment mappings",
	}
	cmd.AddCommand(
		newMappingsListCmd(client),
		newMappingsMineCmd(client),
		newMappingsCreateCmd(client),
		newMappingsUpdateCmd(client),
		newMappingsDeleteCmd(client),
	)
	return cmd
}

func newMappingsListCmd(client *api.Client) *cobra.Command {
	var interpolate bool
	cmd := &cobra.Command{
		Use:   "list <project-id>",
		Short: "List deployment mappings for a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var (
				mappings []api.DeploymentMapping
				err      error
			)
			if interpolate {
				mappings, err = client.ListInterpolatedDeploymentMappings(args[0])
			} else {
				mappings, err = client.ListDeploymentMappings(args[0])
			}
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(mappings)
			}
			rows := [][]string{{"ID", "ENVIRONMENT", "BRANCH", "AUTO-DEPLOY"}}
			for _, m := range mappings {
				autoDeploy := "no"
				if m.AutoDeploy {
					autoDeploy = "yes"
				}
				rows = append(rows, []string{m.ID, m.EnvironmentID, m.Branch, autoDeploy})
			}
			printTable(rows)
			return nil
		},
	}
	cmd.Flags().BoolVar(&interpolate, "interpolate", false, "Interpolate wildcard branches")
	return cmd
}

func newMappingsMineCmd(client *api.Client) *cobra.Command {
	var ignoreBranches []string
	var user string
	cmd := &cobra.Command{
		Use:   "mine",
		Short: "List the deployment mappings you last changed, across all projects",
		Long: `Lists deployment mappings across all environments where "updated by" is you.

Mappings on the branches given by --ignore-branches are left out. The default
ignores "release". Pass --ignore-branches "" to include every branch.

Wildcard mappings (environment "test-*") are not listed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			who := &api.SessionInfo{}
			if user != "" {
				who.FullName = user
			} else {
				session, err := client.GetSession()
				if err != nil {
					return fmt.Errorf("get session: %w", err)
				}
				who = session
			}

			all, err := client.ListAllDeploymentMappings()
			if err != nil {
				return err
			}
			if len(all.FailedEnvs) > 0 {
				fmt.Fprintf(os.Stderr, "warning: %d of %d environments failed to load: %s\n",
					len(all.FailedEnvs), all.TotalEnvs, strings.Join(all.FailedEnvIDs(), ", "))
			}
			mappings := api.FilterMappings(all.Mappings, who, ignoreBranches)

			if jsonMode {
				return printJSON(mappings)
			}
			if len(mappings) == 0 {
				fmt.Println("No mappings found.")
				return nil
			}
			rows := [][]string{{"PROJECT", "ENVIRONMENT", "BRANCH", "AUTO-DEPLOY", "UPDATED AT"}}
			for _, m := range mappings {
				autoDeploy := "no"
				if m.AutoDeploy {
					autoDeploy = "yes"
				}
				updatedAt := ""
				if !m.UpdatedAt.IsZero() {
					updatedAt = m.UpdatedAt.Format("2006-01-02 15:04")
				}
				rows = append(rows, []string{m.ProjectID, m.EnvironmentID, m.Branch, autoDeploy, updatedAt})
			}
			printTable(rows)
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&ignoreBranches, "ignore-branches", api.DefaultIgnoredBranches,
		"Comma-separated branches to leave out; pass \"\" to ignore none")
	cmd.Flags().StringVarP(&user, "user", "u", "",
		"Match this name against \"updated by\" instead of your own session, e.g. \"Jane Doe\"")
	return cmd
}

func newMappingsCreateCmd(client *api.Client) *cobra.Command {
	var envID, branch string
	var autoDeploy bool
	cmd := &cobra.Command{
		Use:   "create <project-id>",
		Short: "Create a deployment mapping",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := api.CreateMappingRequest{
				EnvironmentID: envID,
				Branch:        branch,
				AutoDeploy:    autoDeploy,
			}
			mapping, err := client.CreateDeploymentMapping(args[0], req)
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(mapping)
			}
			fmt.Printf("Created mapping %s (project: %s, env: %s, branch: %s)\n",
				mapping.ID, args[0], envID, branch)
			return nil
		},
	}
	cmd.Flags().StringVarP(&envID, "environment", "e", "", "Target environment ID (required)")
	cmd.Flags().StringVarP(&branch, "branch", "b", "", "Branch to map (required)")
	cmd.Flags().BoolVar(&autoDeploy, "auto-deploy", false, "Enable auto-deploy on new releases")
	_ = cmd.MarkFlagRequired("environment")
	_ = cmd.MarkFlagRequired("branch")
	return cmd
}

func newMappingsUpdateCmd(client *api.Client) *cobra.Command {
	var branch string
	var autoDeploy bool
	cmd := &cobra.Command{
		Use:   "update <project-id> <mapping-id>",
		Short: "Update a deployment mapping",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := api.UpdateMappingRequest{
				Branch:     branch,
				AutoDeploy: autoDeploy,
			}
			if err := client.UpdateDeploymentMapping(args[0], args[1], req); err != nil {
				return err
			}
			fmt.Printf("Updated mapping %s\n", args[1])
			return nil
		},
	}
	cmd.Flags().StringVarP(&branch, "branch", "b", "", "New branch (required)")
	cmd.Flags().BoolVar(&autoDeploy, "auto-deploy", false, "Enable auto-deploy on new releases")
	_ = cmd.MarkFlagRequired("branch")
	return cmd
}

func newMappingsDeleteCmd(client *api.Client) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <project-id> <mapping-id>",
		Short: "Delete a deployment mapping",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return fmt.Errorf("pass --yes to confirm deletion of mapping %q", args[1])
			}
			if err := client.DeleteDeploymentMapping(args[0], args[1]); err != nil {
				return err
			}
			fmt.Printf("Deleted mapping %s\n", args[1])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm deletion without prompt")
	return cmd
}
