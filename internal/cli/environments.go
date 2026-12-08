package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/kry-oss/dave-cli2/internal/api"
	"github.com/spf13/cobra"
)

func newEnvironmentsCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "environments",
		Short: "Manage environments",
	}
	cmd.AddCommand(
		newEnvsListCmd(client),
		newEnvsGetCmd(client),
		newEnvsCreateCmd(client),
		newEnvsDeleteCmd(client),
		newEnvsTypesCmd(client),
		newEnvsAttrsCmd(client),
	)
	return cmd
}

func newEnvsListCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all environments",
		RunE: func(cmd *cobra.Command, args []string) error {
			envs, err := client.ListEnvironments()
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(envs)
			}
			rows := [][]string{{"ID", "TYPE"}}
			for _, e := range envs {
				rows = append(rows, []string{e.ID, e.EnvironmentType})
			}
			printTable(rows)
			return nil
		},
	}
}

func newEnvsGetCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "get <env-id>",
		Short: "Get an environment by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			envs, err := client.ListEnvironments()
			if err != nil {
				return err
			}
			for _, e := range envs {
				if e.ID == args[0] {
					if jsonMode {
						return printJSON(e)
					}
					printTable([][]string{
						{"ID", e.ID},
						{"TYPE", e.EnvironmentType},
					})
					return nil
				}
			}
			fmt.Fprintf(os.Stderr, "error: environment %q not found\n", args[0])
			os.Exit(ExitNotFound)
			return nil
		},
	}
}

func newEnvsCreateCmd(client *api.Client) *cobra.Command {
	var typeID string
	cmd := &cobra.Command{
		Use:   "create <env-id>",
		Short: "Create a new environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := client.CreateEnvironment(args[0], typeID); err != nil {
				return err
			}
			fmt.Printf("Created environment %q\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVarP(&typeID, "type", "t", "", "Environment type ID (required)")
	_ = cmd.MarkFlagRequired("type")
	return cmd
}

func newEnvsDeleteCmd(client *api.Client) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <env-id>",
		Short: "Delete an environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return fmt.Errorf("pass --yes to confirm deletion of environment %q", args[0])
			}
			if err := client.DeleteEnvironment(args[0]); err != nil {
				return err
			}
			fmt.Printf("Deleted environment %q\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm deletion without prompt")
	return cmd
}

func newEnvsTypesCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "types",
		Short: "List available environment types",
		RunE: func(cmd *cobra.Command, args []string) error {
			types, err := client.ListEnvironmentTypes()
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(types)
			}
			rows := [][]string{{"ID", "NAME"}}
			for _, t := range types {
				rows = append(rows, []string{t.ID, t.Name})
			}
			printTable(rows)
			return nil
		},
	}
}

func newEnvsAttrsCmd(client *api.Client) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attrs",
		Short: "Manage environment attributes",
	}
	cmd.AddCommand(
		newEnvsAttrsListCmd(client),
		newEnvsAttrsSetCmd(client),
		newEnvsAttrsDeleteCmd(client),
	)
	return cmd
}

func newEnvsAttrsListCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "list <env-id>",
		Short: "List attributes for an environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			attrs, err := client.GetEnvironmentAttributes(args[0])
			if err != nil {
				return err
			}
			if jsonMode {
				return printJSON(attrs)
			}
			rows := [][]string{{"KEY", "VALUE"}}
			for _, a := range attrs {
				rows = append(rows, []string{a.Key, a.Value})
			}
			printTable(rows)
			return nil
		},
	}
}

func newEnvsAttrsSetCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "set <env-id> <key=value> [key=value ...]",
		Short: "Set one or more attributes on an environment",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			envID := args[0]
			existing, err := client.GetEnvironmentAttributes(envID)
			if err != nil {
				return err
			}
			existingKeys := make(map[string]bool, len(existing))
			for _, a := range existing {
				existingKeys[a.Key] = true
			}
			for _, kv := range args[1:] {
				parts := strings.SplitN(kv, "=", 2)
				if len(parts) != 2 {
					return fmt.Errorf("invalid key=value pair: %q", kv)
				}
				attr := api.EnvironmentAttribute{Key: parts[0], Value: parts[1]}
				var err error
				if existingKeys[attr.Key] {
					err = client.UpdateEnvironmentAttribute(envID, attr)
				} else {
					err = client.CreateEnvironmentAttribute(envID, attr)
				}
				if err != nil {
					return err
				}
			}
			fmt.Printf("Updated attributes for environment %q\n", envID)
			return nil
		},
	}
}

func newEnvsAttrsDeleteCmd(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <env-id> <key> [key ...]",
		Short: "Delete one or more attributes from an environment",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			envID := args[0]
			for _, key := range args[1:] {
				if err := client.DeleteEnvironmentAttribute(envID, key); err != nil {
					return err
				}
			}
			fmt.Printf("Deleted %d attribute(s) from environment %q\n", len(args)-1, envID)
			return nil
		},
	}
}
