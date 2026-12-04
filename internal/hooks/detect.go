package hooks

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxScanDepth is how many directories below a root Detect looks for repositories.
const maxScanDepth = 5

// Manager is a hook manager DevTrack knows how to coexist with.
type Manager struct {
	Name    string
	Markers []string // files or directories in the work tree that show it is used
	Note    string   // how it coexists with DevTrack
}

const reinstallNote = "its hooks in .git/hooks run first through DevTrack's shims; " +
	"to install them anew, run \"devtrack uninstall\", its install command, then \"devtrack install\""

// Managers lists the hook managers Detect looks for.
var Managers = []Manager{
	{
		Name:    "husky",
		Markers: []string{".husky"},
		Note: "it sets core.hooksPath in the repository, which takes precedence over DevTrack's, " +
			"so DevTrack records nothing there",
	},
	{
		Name: "lefthook",
		Markers: []string{
			"lefthook.yml", ".lefthook.yml", "lefthook.yaml", ".lefthook.yaml",
			"lefthook.toml", ".lefthook.toml", "lefthook.json", ".lefthook.json",
		},
		Note: reinstallNote,
	},
	{
		Name:    "pre-commit",
		Markers: []string{".pre-commit-config.yaml"},
		Note:    reinstallNote,
	},
}

// Finding is a hook manager used in a repository.
type Finding struct {
	Repo    string
	Manager Manager
}

// Detect looks for repositories under roots that use a hook manager. Missing
// or unreadable directories are skipped.
func Detect(roots []string) []Finding {
	var found []Finding
	for _, root := range roots {
		root = filepath.Clean(root)
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if d.Name() == "node_modules" || depth(root, path) > maxScanDepth {
				return fs.SkipDir
			}
			if !exists(filepath.Join(path, ".git")) {
				return nil
			}
			found = append(found, managersIn(path)...)
			return fs.SkipDir
		})
	}
	return found
}

func managersIn(repo string) []Finding {
	var found []Finding
	for _, m := range Managers {
		for _, marker := range m.Markers {
			if exists(filepath.Join(repo, marker)) {
				found = append(found, Finding{Repo: repo, Manager: m})
				break
			}
		}
	}
	return found
}

func depth(root, path string) int {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." {
		return 0
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
