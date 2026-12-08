package cli

import (
	"fmt"
	"os"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/spf13/cobra"
)

func newProjectsCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "projects",
		Short: "Manage projects",
	}
	cmd.AddCommand(
		newProjectsListCmd(client),
		newProjectsGetCmd(client),
		newProjectsCreateCmd(client),
		newProjectsDeleteCmd(client),
	)
	return cmd
}

func newProjectsListCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all projects",
		RunE: func(cmd *cobra.Command, args []string) error {
			projects, err := client.ListProjects()
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(projects)
			}
			rows := [][]string{{"ID", "REPOSITORY", "SERVICE NAME"}}
			for _, p := range projects {
				rows = append(rows, []string{p.ID, p.Repository, p.ServiceName})
			}
			printTable(rows)
			return nil
		},
	}
}

func newProjectsGetCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "get <project-id>",
		Short: "Get a project by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			projects, err := client.ListProjects()
			if err != nil {
				return err
			}
			for _, p := range projects {
				if p.ID == args[0] {
					if jsonMode {
						return printJSON(p)
					}
					rows := [][]string{
						{"ID", p.ID},
						{"REPOSITORY", p.Repository},
						{"SERVICE NAME", p.ServiceName},
					}
					if !p.CreatedAt.IsZero() {
						rows = append(rows, []string{"CREATED AT", p.CreatedAt.Format("2006-01-02 15:04:05")})
					}
					if !p.UpdatedAt.IsZero() {
						rows = append(rows, []string{"UPDATED AT", p.UpdatedAt.Format("2006-01-02 15:04:05")})
					}
					printTable(rows)
					return nil
				}
			}
			fmt.Fprintf(os.Stderr, "error: project %q not found\n", args[0])
			os.Exit(ExitNotFound)
			return nil
		},
	}
}

func newProjectsCreateCmd(client *api.Client) *cobra.Command {
	var repository, serviceName string
	cmd := &cobra.Command{
		Use:   "create <project-id>",
		Short: "Create a new project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := client.CreateProject(args[0], repository, serviceName); err != nil {
				return err
			}
			fmt.Printf("Created project %q\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVarP(&repository, "repository", "r", "", "GitHub repository (required)")
	cmd.Flags().StringVarP(&serviceName, "service-name", "s", "", "Service name (required)")
	_ = cmd.MarkFlagRequired("repository")
	_ = cmd.MarkFlagRequired("service-name")
	return cmd
}

func newProjectsDeleteCmd(client *api.Client) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <project-id>",
		Short: "Delete a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return fmt.Errorf("pass --yes to confirm deletion of project %q", args[0])
			}
			if err := client.DeleteProject(args[0]); err != nil {
				return err
			}
			fmt.Printf("Deleted project %q\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm deletion without prompt")
	return cmd
}
