package output

import "context"

// Asker is an output that can ask the user questions and wait for the answer.
type Asker interface {
	// KeepWaiting asks whether to keep waiting for the unreachable host called name.
	KeepWaiting(ctx context.Context, name string) (bool, error)
}
