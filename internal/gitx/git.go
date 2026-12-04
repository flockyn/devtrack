package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Run runs git with args in the current directory, feeding it stdin when not
// nil, and returns its output without the trailing newline.
func Run(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), ctxErr)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, msg)
	}
	return strings.TrimRight(stdout.String(), "\r\n"), nil
}

// ConfigText returns the value of key in the config file content text, and
// whether it is set.
func ConfigText(ctx context.Context, text []byte, key string) (string, bool, error) {
	return configGet(ctx, bytes.NewReader(text), "config", "--file", "-", "--get", key)
}

// SystemConfig returns the value of key in the system Git config, and whether it is set.
func SystemConfig(ctx context.Context, key string) (string, bool, error) {
	return configGet(ctx, nil, "config", "--system", "--get", key)
}

// configGet runs "git config --get" and treats exit code 1 as unset.
func configGet(ctx context.Context, stdin io.Reader, args ...string) (string, bool, error) {
	out, err := Run(ctx, stdin, args...)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}
