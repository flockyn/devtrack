package cli

import (
	"bytes"
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/tui"
)

// stdoutIsTerminal reports whether the root command's output is a terminal.
var stdoutIsTerminal = isTerminal

// openTUI opens the terminal UI; tests replace it. It is set in init, as
// the TUI runs commands of the root that calls it.
var openTUI func(cmd *cobra.Command, version string) error

func init() { openTUI = runTUI }

// runTUI runs the terminal UI on today until the user quits it. Colors
// follow the terminal, and NO_COLOR turns them off.
func runTUI(cmd *cobra.Command, version string) error {
	deps, loc, err := tuiDeps(cmd, version)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	m := tui.New(ctx, deps, time.Now().In(loc), lipgloss.NewRenderer(cmd.OutOrStdout()))
	_, err = tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx),
		tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout())).Run()
	return err
}

// tuiDeps wires the TUI to the store, the shared entry parser and the
// pipeline, with the config that cmd's flags name, and returns its time zone.
func tuiDeps(cmd *cobra.Command, version string) (tui.Deps, *time.Location, error) {
	n, err := openNotes(cmd)
	if err != nil {
		return tui.Deps{}, nil, err
	}
	return tui.Deps{
		Day: n.store.Day,
		Add: func(ctx context.Context, day time.Time, line string) error {
			e, err := collector.ParseEntry(line)
			if err != nil {
				return err
			}
			e.Text = n.redact.Redact(e.Text)
			return n.store.Append(ctx, e.Note(day.Truncate(time.Second)))
		},
		Preview: func(ctx context.Context, day time.Time) (string, error) {
			return previewPlain(ctx, cmd, n, day)
		},
		Run: func(ctx context.Context, day time.Time) (string, error) {
			return runCommand(ctx, cmd, version, "daily", "--date", day.Format(time.DateOnly))
		},
		Status: func(ctx context.Context) (string, error) {
			return runCommand(ctx, cmd, version, "status")
		},
	}, n.loc, nil
}

// previewPlain returns the day's report section merged without the LLM and
// without looking up changes, so that it is quick and works offline.
func previewPlain(ctx context.Context, cmd *cobra.Command, n *notes, day time.Time) (string, error) {
	_, cfg, err := loadConfig(cmd)
	if err != nil {
		return "", err
	}
	plain := *cfg
	plain.LLM = nil
	m, err := pipeline.NewMerger(&plain)
	if err != nil {
		return "", err
	}
	doc, err := readReport(cfg.LogRepo.Path, cfg.Report.Filename, day)
	if err != nil {
		return "", err
	}
	evs, err := n.store.Day(ctx, day)
	if err != nil {
		return "", err
	}
	merged, err := m.Merge(ctx, doc, pipeline.BuildDay(day, evs, nil))
	return string(merged.Section), err
}

// runCommand runs the devtrack command args, with cmd's --config, and
// returns what it printed.
func runCommand(ctx context.Context, cmd *cobra.Command, version string, args ...string) (string, error) {
	if path, _ := cmd.Flags().GetString(configFlag); path != "" {
		args = append(args, "--"+configFlag, path)
	}
	root := NewRootCmd(version)
	var out bytes.Buffer
	root.SetIn(&bytes.Buffer{})
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	return out.String(), err
}
