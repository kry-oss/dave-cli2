package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/spf13/cobra"
)

// Terminal deployment conclusions — polling stops when any of these is reached.
var terminalConclusions = map[string]bool{
	"success":   true,
	"failure":   true,
	"error":     true,
	"skipped":   true,
	"timed_out": true,
	"cancelled": true,
}

func newDeploymentsCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deployments",
		Short: "Manage deployments",
	}
	cmd.AddCommand(
		newDeploymentsListCmd(client),
		newDeploymentsGetCmd(client),
		newDeploymentsCreateCmd(client),
		newDeploymentsWaitCmd(client),
	)
	return cmd
}

func newDeploymentsListCmd(client *api.Client) *cobra.Command {
	var environment string
	var limit int
	cmd := &cobra.Command{
		Use:   "list <project-id>",
		Short: "List deployments for a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			deps, err := client.ListDeployments(args[0], environment, limit)
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(deps)
			}
			rows := [][]string{{"ID", "ENVIRONMENT", "RELEASE", "STATUS", "CONCLUSION"}}
			for _, d := range deps {
				status, conclusion := "", ""
				if d.LatestStatus != nil {
					status = d.LatestStatus.Status
					conclusion = d.LatestStatus.Conclusion
				}
				rows = append(rows, []string{d.ID, d.EnvironmentID, d.ReleaseID, status, conclusion})
			}
			printTable(rows)
			return nil
		},
	}
	cmd.Flags().StringVarP(&environment, "environment", "e", "", "Filter by environment ID")
	cmd.Flags().IntVarP(&limit, "limit", "l", 20, "Maximum number of deployments to return")
	return cmd
}

func newDeploymentsGetCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "get <project-id> <deployment-id>",
		Short: "Get detailed info for a deployment",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := client.GetDeploymentInfo(args[0], args[1])
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(info)
			}
			d := info.Deployment
			status, conclusion := "", ""
			if d.LatestStatus != nil {
				status = d.LatestStatus.Status
				conclusion = d.LatestStatus.Conclusion
			}
			printTable([][]string{
				{"ID", d.ID},
				{"PROJECT", d.ProjectID},
				{"ENVIRONMENT", d.EnvironmentID},
				{"RELEASE", d.ReleaseID},
				{"GH RUN", d.GHRunID},
				{"STATUS", status},
				{"CONCLUSION", conclusion},
				{"CREATED AT", d.CreatedAt.Format("2006-01-02 15:04:05")},
			})
			return nil
		},
	}
}

func newDeploymentsCreateCmd(client *api.Client) *cobra.Command {
	var envID, releaseID string
	cmd := &cobra.Command{
		Use:   "create <project-id>",
		Short: "Trigger a new deployment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := api.CreateDeploymentRequest{
				EnvironmentID: envID,
				ReleaseID:     releaseID,
			}
			if err := client.CreateDeployment(args[0], req); err != nil {
				return err
			}
			fmt.Printf("Deployment triggered for project %q (env: %s, release: %s)\n", args[0], envID, releaseID)
			return nil
		},
	}
	cmd.Flags().StringVarP(&envID, "environment", "e", "", "Target environment ID (required)")
	cmd.Flags().StringVarP(&releaseID, "release", "r", "", "Release ID to deploy (required)")
	_ = cmd.MarkFlagRequired("environment")
	_ = cmd.MarkFlagRequired("release")
	return cmd
}

func newDeploymentsWaitCmd(client *api.Client) *cobra.Command {
	var interval int
	var timeout int
	cmd := &cobra.Command{
		Use:   "wait <project-id> <deployment-id>",
		Short: "Poll until a deployment reaches a terminal state",
		Long: `Polls the deployment status until it reaches a terminal conclusion
(success, failure, error, skipped, timed_out, cancelled).

Exits 0 on success, 1 on failure/error/timeout.
Useful for CI/CD pipelines and AI agents waiting for deploy results.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			projectID := args[0]
			deploymentID := args[1]
			tick := time.Duration(interval) * time.Second
			deadline := time.Now().Add(time.Duration(timeout) * time.Second)

			fmt.Fprintf(os.Stderr, "Waiting for deployment %s...\n", deploymentID)

			for {
				info, err := client.GetDeploymentInfo(projectID, deploymentID)
				if err != nil {
					return fmt.Errorf("get deployment info: %w", err)
				}

				d := info.Deployment
				status, conclusion := "", ""
				if d.LatestStatus != nil {
					status = d.LatestStatus.Status
					conclusion = d.LatestStatus.Conclusion
				}

				if terminalConclusions[conclusion] {
					if jsonMode {
						return printJSON(info)
					}
					fmt.Printf("Deployment %s: status=%s conclusion=%s\n", deploymentID, status, conclusion)
					if conclusion != "success" {
						os.Exit(ExitError)
					}
					return nil
				}

				if time.Now().After(deadline) {
					fmt.Fprintf(os.Stderr, "error: timed out waiting for deployment %s (status=%s conclusion=%s)\n",
						deploymentID, status, conclusion)
					os.Exit(ExitError)
				}

				fmt.Fprintf(os.Stderr, "  status=%s conclusion=%s — waiting %ds...\n", status, conclusion, interval)
				time.Sleep(tick)
			}
		},
	}
	cmd.Flags().IntVarP(&interval, "interval", "i", 10, "Poll interval in seconds")
	cmd.Flags().IntVarP(&timeout, "timeout", "t", 600, "Maximum seconds to wait before giving up")
	return cmd
}
