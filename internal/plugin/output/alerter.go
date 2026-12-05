package output

import "context"

// Alerter is an output that can tell the user a run failed.
type Alerter interface {
	// Alert sends text, which says what failed.
	Alert(ctx context.Context, text string) error
}
