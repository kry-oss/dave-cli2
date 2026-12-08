package cli

import (
	"fmt"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/spf13/cobra"
)

func newBuildCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Trigger CI/CD builds",
	}
	cmd.AddCommand(newBuildDispatchCmd(client))
	return cmd
}

func newBuildDispatchCmd(client *api.Client) *cobra.Command {
	var ref string
	cmd := &cobra.Command{
		Use:   "dispatch <project-id>",
		Short: "Dispatch a build for a project ref",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := api.DispatchBuildRequest{Ref: ref}
			if err := client.DispatchBuild(args[0], req); err != nil {
				return err
			}
			fmt.Printf("Build dispatched for project %q (ref: %s)\n", args[0], ref)
			return nil
		},
	}
	cmd.Flags().StringVarP(&ref, "ref", "r", "", "Git ref (branch, tag, or SHA) to build (required)")
	_ = cmd.MarkFlagRequired("ref")
	return cmd
}
