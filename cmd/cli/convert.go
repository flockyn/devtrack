package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/docx"
)

func newConvertCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "convert",
		Short: "Convert a Markdown report to another format",
		Args:  cobra.NoArgs,
	}
	var out string
	docxCmd := &cobra.Command{
		Use:   "docx <in.md>",
		Short: "Convert a Markdown report to a Word .docx file",
		Long: `Convert a Markdown report to a Word .docx file, written next to the input
with a .docx extension unless -o names another path.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConvertDocx(cmd, args[0], out)
		},
	}
	docxCmd.Flags().StringVarP(&out, "output", "o", "", "output file (default: the input path with .docx)")
	cmd.AddCommand(docxCmd)
	return cmd
}

func runConvertDocx(cmd *cobra.Command, in, out string) error {
	md, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	b, err := docx.Convert(md)
	if err != nil {
		return err
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".docx"
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s\n", out)
	return err
}
