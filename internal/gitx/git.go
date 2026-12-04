package gitx

import (
	"context"
	"io"
)

// Run runs git with args in the current directory, feeding it stdin when not
// nil, and returns its output without the trailing newline.
func Run(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	return "", nil
}

// ConfigText returns the value of key in the config file content text, and
// whether it is set.
func ConfigText(ctx context.Context, text []byte, key string) (string, bool, error) {
	return "", false, nil
}

// SystemConfig returns the value of key in the system Git config, and whether it is set.
func SystemConfig(ctx context.Context, key string) (string, bool, error) {
	return "", false, nil
}
