package hooks

// Manager is a hook manager DevTrack knows how to coexist with.
type Manager struct {
	Name    string
	Markers []string // files or directories in the work tree that show it is used
	Note    string   // how it coexists with DevTrack
}

// Managers lists the hook managers Detect looks for.
var Managers []Manager

// Finding is a hook manager used in a repository.
type Finding struct {
	Repo    string
	Manager Manager
}

// Detect looks for repositories under roots that use a hook manager. Missing
// or unreadable directories are skipped.
func Detect(roots []string) []Finding {
	return nil
}

func depth(root, path string) int {
	return 0
}
