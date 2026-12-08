package gitx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// waitDelay is how long Run waits for git's output pipes to close once git is
// stopped or has exited; a child of git, as on Windows, may hold them open.
const waitDelay = 200 * time.Millisecond

// Run runs git with args in the current directory, feeding it stdin when not
// nil, and returns its output without the trailing newline.
func Run(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.WaitDelay = waitDelay
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := runError(ctx, cmd, cmd.Run()); err != nil {
		return "", err
	}
	return strings.TrimRight(stdout.String(), "\r\n"), nil
}

// Lines runs git with args in the current directory and hands each line of
// its output, without the line break, to each until each returns false, which
// stops git. It returns git's error, or nil once stopped that way.
func Lines(ctx context.Context, each func(line string) bool, args ...string) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.WaitDelay = waitDelay
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	stopped := false
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), 16<<20)
	for !stopped && sc.Scan() {
		stopped = !each(strings.TrimSuffix(sc.Text(), "\r"))
	}
	if stopped {
		stop()
		_ = cmd.Wait()
		return nil
	}
	_, _ = io.Copy(io.Discard, out)
	return runError(ctx, cmd, cmd.Wait())
}

// runError returns the failure err of cmd, which writes its stderr to a
// bytes.Buffer, naming its args: the context's error when stopped, else
// git's message; nil without a failure.
func runError(ctx context.Context, cmd *exec.Cmd, err error) error {
	if err == nil {
		return nil
	}
	args := strings.Join(cmd.Args[1:], " ")
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("git %s: %w", args, ctxErr)
	}
	msg := ""
	if b, ok := cmd.Stderr.(*bytes.Buffer); ok {
		msg = strings.TrimSpace(b.String())
	}
	if msg == "" {
		return fmt.Errorf("git %s: %w", args, err)
	}
	return fmt.Errorf("git %s: %w: %s", args, err, msg)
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

// Version returns the version of the git on PATH, such as "2.47.1".
func Version(ctx context.Context) (string, error) {
	out, err := Run(ctx, nil, "version")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(strings.TrimPrefix(out, "git version "))
	if len(fields) == 0 {
		return "", fmt.Errorf("unrecognised git version output %q", out)
	}
	return fields[0], nil
}

// VersionAtLeast reports whether version v is major.minor or later.
func VersionAtLeast(v string, major, minor int) (bool, error) {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return false, fmt.Errorf("unrecognised Git version %q", v)
	}
	gotMajor, errMajor := strconv.Atoi(parts[0])
	gotMinor, errMinor := strconv.Atoi(parts[1])
	if errMajor != nil || errMinor != nil {
		return false, fmt.Errorf("unrecognised Git version %q", v)
	}
	return gotMajor > major || gotMajor == major && gotMinor >= minor, nil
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
