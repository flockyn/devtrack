package cli

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/event"
)

var idPrefixRE = regexp.MustCompile(`^[0-9a-f]{4,16}$`)

func newRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Remove a manual entry by the id that list shows",
		Long: `Remove a manual entry by its id, or the first characters of it (at least 4),
as shown by "devtrack list". The entry stays in the local store with a removal
record after it, so the store remains append-only.`,
		Args: cobra.ExactArgs(1),
		RunE: runRm,
	}
}

func runRm(cmd *cobra.Command, args []string) error {
	id := strings.ToLower(strings.TrimSpace(args[0]))
	if !idPrefixRE.MatchString(id) {
		return fmt.Errorf("%q is not an entry id; use an id that \"devtrack list\" shows", args[0])
	}
	n, err := openNotes(cmd)
	if err != nil {
		return err
	}
	found, err := n.store.Find(cmd.Context(), id)
	if err != nil {
		return err
	}
	switch {
	case len(found) == 0:
		return fmt.Errorf("no manual entry with id %s; \"devtrack list --date YYYY-MM-DD\" shows a day's ids", id)
	case len(found) > 1:
		ids := make([]string, len(found))
		for i, e := range found {
			ids[i] = e.ID
		}
		return fmt.Errorf("id %s matches %d entries (%s); give more of it", id, len(found), strings.Join(ids, ", "))
	case found[0].Type != event.Note:
		return fmt.Errorf("%s is a Git %s event; only manual entries can be removed", shortID(found[0].ID), found[0].Type)
	}
	target := found[0]
	if err := n.store.Append(cmd.Context(), event.Remove(target, time.Now().In(n.loc))); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Removed %s  %s  %s  %s  %s\n",
		shortID(target.ID), target.Time.In(n.loc).Format(time.DateOnly), target.When(n.loc), target.Label(), target.Describe())
	return err
}
