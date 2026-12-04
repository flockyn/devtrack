package scheduler

import (
	"context"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helperEnv makes the test binary act as a command: it echoes its standard
// input, or with "fail" writes to standard error and exits 1.
const helperEnv = "DEVTRACK_TEST_SCHEDULER_HELPER"

func TestMain(m *testing.M) {
	if _, ok := os.LookupEnv(helperEnv); ok {
		os.Exit(helper(os.Args[len(os.Args)-1]))
	}
	os.Exit(m.Run())
}

func helper(arg string) int {
	if arg == "fail" {
		fmt.Fprint(os.Stderr, "no crontab for you\n")
		return 1
	}
	in, _ := io.ReadAll(os.Stdin)
	fmt.Print("got " + string(in))
	return 0
}

func helperCommand(t *testing.T, arg, stdin string) Command {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	t.Setenv(helperEnv, "1")
	return Command{Name: exe, Args: []string{"-test.run=^$", arg}, Stdin: stdin}
}

func TestExecReturnsStandardOutput(t *testing.T) {
	out, err := Exec{}.Run(context.Background(), helperCommand(t, "echo", "a line\n"))
	require.NoError(t, err)
	assert.Equal(t, "got a line\n", out)
}

func TestExecErrorsCarryStandardError(t *testing.T) {
	_, err := Exec{}.Run(context.Background(), helperCommand(t, "fail", ""))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exit status 1: no crontab for you")
}
