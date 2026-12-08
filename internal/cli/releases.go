package cli

import (
	"fmt"
	"os"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/spf13/cobra"
)

func newReleasesCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "releases",
		Short: "Manage releases",
	}
	cmd.AddCommand(
		newReleasesListCmd(client),
		newReleasesGetCmd(client),
	)
	return cmd
}

func newReleasesListCmd(client *api.Client) *cobra.Command {
	var branch string
	var limit int
	cmd := &cobra.Command{
		Use:   "list <project-id>",
		Short: "List releases for a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			releases, err := client.ListReleases(args[0], branch, limit)
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(releases)
			}
			rows := [][]string{{"ID", "BRANCH", "VERSION", "COMMIT"}}
			for _, r := range releases {
				sha := r.CommitSHA
				if len(sha) > 8 {
					sha = sha[:8]
				}
				rows = append(rows, []string{r.ID, r.Branch, r.Version, sha})
			}
			printTable(rows)
			return nil
		},
	}
	cmd.Flags().StringVarP(&branch, "branch", "b", "", "Filter by branch")
	cmd.Flags().IntVarP(&limit, "limit", "l", 20, "Maximum number of releases to return")
	return cmd
}

func newReleasesGetCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "get <project-id> <release-id>",
		Short: "Get detailed info for a release",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := client.GetReleaseInfo(args[0], args[1])
			if err != nil {
				return err
			}
			if info == nil {
				fmt.Fprintf(os.Stderr, "error: release %q not found\n", args[1])
				os.Exit(ExitNotFound)
			}
			if jsonMode {
				return printJSON(info)
			}
			r := info.Release
			c := info.Commit
			printTable([][]string{
				{"ID", r.ID},
				{"BRANCH", r.Branch},
				{"VERSION", r.Version},
				{"COMMIT", c.ShortSHA + " " + firstLine(c.Message)},
				{"AUTHOR", c.Author.Name + " <" + c.Author.Email + ">"},
				{"DATE", c.Author.Date},
			})
			return nil
		},
	}
}

func firstLine(s string) string {
	for i, c := range s {
		if c == '\n' {
			return s[:i]
		}
	}
	return s
}
