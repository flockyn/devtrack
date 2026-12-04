package hooks

// Shim returns the script for hook name. It calls binary and runs the hook in
// previous, the core.hooksPath set before DevTrack, or else the repository's own.
func Shim(name, binary, previous string) ([]byte, error) {
	return nil, nil
}

// shellQuote quotes s as one POSIX shell word.
func shellQuote(s string) string { return s }
