package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/config"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Check or print the config file",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "validate",
		Short: "Check the config file, including env: secret references",
		Args:  cobra.NoArgs,
		RunE:  runConfigValidate,
	}, &cobra.Command{
		Use:   "show",
		Short: "Print the config with defaults filled in and secrets masked",
		Args:  cobra.NoArgs,
		RunE:  runConfigShow,
	})
	return cmd
}

func runConfigValidate(cmd *cobra.Command, _ []string) error {
	path, cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	if err := cfg.CheckSecrets(os.LookupEnv); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is valid\n", path)
	return err
}

func runConfigShow(cmd *cobra.Command, _ []string) error {
	path, cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "# %s (secrets masked)\n", path); err != nil {
		return err
	}
	return cfg.Show(cmd.OutOrStdout())
}

// loadConfig finds and loads the config file, pointing to init when it is missing.
func loadConfig(cmd *cobra.Command) (string, *config.Config, error) {
	path, found, err := configPath(cmd)
	if err != nil {
		return "", nil, err
	}
	if !found {
		return "", nil, fmt.Errorf("no config file at %s; run \"devtrack init\" to create one", path)
	}
	cfg, err := config.Load(path)
	return path, cfg, err
}
