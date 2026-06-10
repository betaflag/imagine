package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/betaflag/imagine/internal/config"
	"github.com/betaflag/imagine/internal/gemini"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage the config file",
	}
	cmd.AddCommand(newConfigPathCmd(), newConfigGetCmd(), newConfigSetCmd())
	return cmd
}

func newConfigPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Print the config file location",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := config.Path()
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), path)
			return nil
		},
	}
}

// Settable keys. api_key is managed by 'imagine auth login' so it never
// lands in shell history via config set.
const settableKeys = "default_model"

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Print a config value (keys: " + settableKeys + ")",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			switch args[0] {
			case "default_model":
				fmt.Fprintln(cmd.OutOrStdout(), cfg.DefaultModel)
				return nil
			case "api_key":
				return fmt.Errorf("api_key is not readable; run 'imagine auth status' instead")
			default:
				return fmt.Errorf("unknown key %q (keys: %s)", args[0], settableKeys)
			}
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set <key> <value>",
		Short:   "Set a config value (keys: " + settableKeys + ")",
		Example: `  imagine config set default_model gemini-3.1-flash-image`,
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]
			switch key {
			case "default_model":
				if _, ok := gemini.ModelByID(value); !ok {
					return fmt.Errorf("unknown model %q\nAvailable models: %s",
						value, strings.Join(gemini.ModelIDs(), ", "))
				}
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				cfg.DefaultModel = value
				return config.Save(cfg)
			case "api_key":
				return fmt.Errorf("set the API key with 'imagine auth login', not config set")
			default:
				return fmt.Errorf("unknown key %q (keys: %s)", key, settableKeys)
			}
		},
	}
}
