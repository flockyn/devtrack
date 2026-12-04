package platform

import "fmt"

// InsecureFileError reports a file that others can access, with the exact
// command that fixes it. FixPrivateFile applies the same fix.
type InsecureFileError struct {
	Path    string
	Problem string // what is wrong, e.g. "is readable by group or others (mode 0644)"
	Fix     string // the command that fixes it
}

// Error returns the path, the problem and the fix as one message.
func (e *InsecureFileError) Error() string {
	return fmt.Sprintf("%s %s; fix it with: %s", e.Path, e.Problem, e.Fix)
}
