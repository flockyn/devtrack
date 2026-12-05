package cli

import "github.com/spf13/cobra"

// stdoutIsTerminal reports whether the root command's output is a terminal.
var stdoutIsTerminal = isTerminal

// openTUI runs the terminal UI until the user quits it.
var openTUI = func(cmd *cobra.Command, version string) error { return nil }
