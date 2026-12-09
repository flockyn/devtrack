package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/config"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Check, print or edit the config file",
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
	}, &cobra.Command{
		Use:   "edit",
		Short: "Edit the config file in the terminal UI's Settings screen",
		Long: `Opens the terminal UI on Settings: every section and key of the config file,
with its default and a description. Saving changes only the values that
changed, in place, once the whole file passes the same check as
config validate; comments, key order and anything else stay as they were.`,
		Args: cobra.NoArgs,
		RunE: runConfigEdit,
	})
	return cmd
}

func runConfigEdit(cmd *cobra.Command, _ []string) error {
	if !stdoutIsTerminal(cmd.OutOrStdout()) {
		return errors.New("config edit needs a terminal; edit the file instead and check it with devtrack config validate")
	}
	return openSettings(cmd)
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
