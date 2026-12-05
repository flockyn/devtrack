package scheduler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrUnsupported is returned when no scheduler backend works on this system.
var ErrUnsupported = errors.New("scheduling is not supported on this system yet")

// Scheduler registers the daily run with one OS scheduler.
type Scheduler interface {
	// Name says where the run is registered, for messages.
	Name() string
	// Install registers s, replacing an earlier registration.
	Install(ctx context.Context, s Schedule) error
	// Remove deletes the registration; it does nothing when there is none.
	Remove(ctx context.Context) error
	// Installed reports whether the run is registered.
	Installed(ctx context.Context) (bool, error)
}

// Service keeps "devtrack bot" running with one OS service manager.
type Service interface {
	// Name says where the bot is registered, for messages.
	Name() string
	// Install registers the bot run by binary and starts it, replacing an
	// earlier registration.
	Install(ctx context.Context, binary string) error
	// Remove stops and deletes the registration; it does nothing when there is none.
	Remove(ctx context.Context) error
}

// Command is a system command and the standard input it reads.
type Command struct {
	Name  string
	Args  []string
	Stdin string
}

// Runner runs system commands and returns their standard output.
type Runner interface {
	Run(ctx context.Context, c Command) (string, error)
}

// Exec runs commands on the system.
type Exec struct{}

// Run runs c; a failure's error includes the command's standard error.
func (Exec) Run(ctx context.Context, c Command) (string, error) {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Stdin = strings.NewReader(c.Stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", c.Name, strings.Join(c.Args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
