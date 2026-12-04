package hooks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Markers around the lines DevTrack adds to the global Git config. Flags after
// beginMarker record what install changed besides the block, so uninstall can undo it.
const (
	beginMarker = "# devtrack:begin"
	endMarker   = "# devtrack:end"
	flagCreated = "created" // the file did not exist
	flagNewline = "newline" // a newline was added before the block
)

// block is the DevTrack section of a global Git config.
type block struct {
	conditions []string // includeIf conditions, such as "gitdir:/home/you/src/"
	include    string   // the file each condition includes
	flags      []string
}

func (b block) render() []byte {
	var s strings.Builder
	if slices.Contains(b.flags, flagNewline) {
		s.WriteString("\n")
	}
	s.WriteString(strings.Join(append([]string{beginMarker}, b.flags...), " ") + "\n")
	s.WriteString("# Written by \"devtrack install\"; \"devtrack uninstall\" removes it.\n")
	for _, c := range b.conditions {
		s.WriteString(b.section(c))
	}
	s.WriteString(endMarker + "\n")
	return []byte(s.String())
}

// section returns the includeIf section for condition c.
func (b block) section(c string) string {
	return fmt.Sprintf("[includeIf \"%s\"]\n\tpath = %s\n", escapeSubsection(c), quoteValue(b.include))
}

// span locates a DevTrack block in content: its byte range, including the
// newline added before it, and its flags.
type span struct {
	start, end int
	flags      []string
}

// findBlock returns the DevTrack block in content, if there is one.
func findBlock(content []byte) (span, bool, error) {
	start := lineIndex(content, beginMarker, 0)
	if start < 0 {
		return span{}, false, nil
	}
	firstEnd := lineEnd(content, start)
	flags := strings.Fields(strings.TrimPrefix(string(content[start:firstEnd]), beginMarker))
	end := lineIndex(content, endMarker, firstEnd)
	if end < 0 {
		return span{}, false, errors.New("found \"" + beginMarker + "\" without \"" + endMarker + "\"; remove the lines between them by hand")
	}
	s := span{start: start, end: lineEnd(content, end), flags: flags}
	if slices.Contains(flags, flagNewline) && s.start > 0 && content[s.start-1] == '\n' {
		s.start--
	}
	return s, true, nil
}

// lineIndex returns the offset of the first line at or after from that starts with prefix, or -1.
func lineIndex(content []byte, prefix string, from int) int {
	for i := from; i < len(content); i = lineEnd(content, i) {
		if bytes.HasPrefix(content[i:], []byte(prefix)) {
			return i
		}
	}
	return -1
}

// lineEnd returns the offset just past the line that contains offset i.
func lineEnd(content []byte, i int) int {
	if n := bytes.IndexByte(content[i:], '\n'); n >= 0 {
		return i + n + 1
	}
	return len(content)
}

// withBlock returns content with b in place of its DevTrack block, or appended.
// existed tells whether the file was there before.
func withBlock(content []byte, existed bool, b block) ([]byte, error) {
	s, found, err := findBlock(content)
	if err != nil {
		return nil, err
	}
	if found {
		b.flags = s.flags
		return slices.Concat(content[:s.start], b.render(), content[s.end:]), nil
	}
	b.flags = nil
	if !existed {
		b.flags = append(b.flags, flagCreated)
	}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		b.flags = append(b.flags, flagNewline)
	}
	return slices.Concat(content, b.render()), nil
}

// withoutBlock returns content without its DevTrack block, and whether the
// file was created by install and now holds nothing else.
func withoutBlock(content []byte) (out []byte, remove bool, err error) {
	s, found, err := findBlock(content)
	if err != nil || !found {
		return content, false, err
	}
	out = slices.Concat(content[:s.start], content[s.end:])
	return out, len(out) == 0 && slices.Contains(s.flags, flagCreated), nil
}

// editFile rewrites the Git config file at path under Git's own lock file, so
// git does not write it at the same time. edit returns the new content, or
// remove=true to delete the file.
func editFile(path string, edit func(old []byte, existed bool) (data []byte, remove bool, err error)) error {
	target, err := resolveLink(path)
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	info, err := os.Stat(target)
	existed := err == nil
	if existed {
		mode = info.Mode().Perm()
	}
	lockPath := target + ".lock"
	lock, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s exists: another git process is changing the config, or crashed; remove it if no git is running", lockPath)
	}
	if err != nil {
		return fmt.Errorf("lock git config: %w", err)
	}
	committed := false
	defer func() {
		_ = lock.Close()
		if !committed {
			_ = os.Remove(lockPath)
		}
	}()
	old, err := os.ReadFile(target)
	if err != nil && existed {
		return fmt.Errorf("read git config: %w", err)
	}
	data, remove, err := edit(old, existed)
	if err != nil {
		return fmt.Errorf("%s: %w", target, err)
	}
	if remove {
		return os.Remove(target)
	}
	if bytes.Equal(old, data) {
		return nil
	}
	if _, err := lock.Write(data); err != nil {
		return fmt.Errorf("write git config: %w", err)
	}
	if err := lock.Close(); err != nil {
		return fmt.Errorf("write git config: %w", err)
	}
	if err := os.Rename(lockPath, target); err != nil {
		return fmt.Errorf("write git config: %w", err)
	}
	committed = true
	return nil
}

// resolveLink follows path when it is a symbolic link, so a linked config
// file (as dotfile managers set up) is edited in place.
func resolveLink(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return "", fmt.Errorf("resolve git config path: %w", err)
	}
	return resolved, nil
}

// escapeSubsection escapes s for a quoted Git config subsection name.
func escapeSubsection(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// quoteValue quotes s as a Git config value.
func quoteValue(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
