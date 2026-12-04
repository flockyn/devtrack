package hooks

// block is the DevTrack section of a global Git config.
type block struct {
	conditions []string // includeIf conditions, such as "gitdir:/home/you/src/"
	include    string   // the file each condition includes
}

// span locates a DevTrack block in content.
type span struct{}

// findBlock returns the DevTrack block in content, if there is one.
func findBlock(content []byte) (span, bool, error) {
	return span{}, false, nil
}

// withBlock returns content with b in place of its DevTrack block, or appended.
// existed tells whether the file was there before.
func withBlock(content []byte, existed bool, b block) ([]byte, error) {
	return content, nil
}

// withoutBlock returns content without its DevTrack block, and whether the
// file was created by install and now holds nothing else.
func withoutBlock(content []byte) (out []byte, remove bool, err error) {
	return content, false, nil
}

// editFile rewrites the Git config file at path under Git's own lock file, so
// git does not write it at the same time. edit returns the new content, or
// remove=true to delete the file.
func editFile(path string, edit func(old []byte, existed bool) (data []byte, remove bool, err error)) error {
	return nil
}

// escapeSubsection escapes s for a quoted Git config subsection name.
func escapeSubsection(s string) string { return s }

// quoteValue quotes s as a Git config value.
func quoteValue(s string) string { return s }
