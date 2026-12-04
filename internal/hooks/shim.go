package hooks

import (
	"bytes"
	_ "embed"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
)

//go:embed shim.sh.tmpl
var shimSource string

var shimTemplate = template.Must(template.New("shim").Parse(shimSource))

// Shim returns the script for hook name. It calls binary and runs the hook in
// previous, the core.hooksPath set before DevTrack, or else the repository's own.
func Shim(name, binary, previous string) ([]byte, error) {
	var b bytes.Buffer
	err := shimTemplate.Execute(&b, struct {
		Name, Binary, Previous string
		Record, Stdin          bool
	}{
		Name:     name,
		Binary:   shellQuote(filepath.ToSlash(binary)),
		Previous: shellQuote(filepath.ToSlash(previous)),
		Record:   slices.Contains(Recorded, name),
		Stdin:    slices.Contains(stdinHooks, name),
	})
	if err != nil {
		return nil, fmt.Errorf("render %s shim: %w", name, err)
	}
	return b.Bytes(), nil
}

// shellQuote quotes s as one POSIX shell word.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
