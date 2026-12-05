package config

import (
	"fmt"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// Upgrade is a change a config written for an earlier 0.x version needs.
type Upgrade struct {
	Key    string // the dotted key to change
	Detail string // what changed, and since which version
	Fix    string // how to change the key
}

// Upgrades returns the changes the config data needs because an earlier 0.x
// version accepted it; none for a current config or one that does not parse.
func Upgrades(data []byte) []Upgrade {
	var raw struct {
		LogRepo LogRepo `toml:"log_repo"`
	}
	if toml.Unmarshal(data, &raw) != nil {
		return nil
	}
	var ups []Upgrade
	if p := raw.LogRepo.Path; relativePath(p) {
		ups = append(ups, Upgrade{
			Key: "log_repo.path",
			Detail: fmt.Sprintf("log_repo.path %q is relative, which v0.1 accepted; "+
				"since v0.2.0 it must be absolute or start with ~/", p),
			Fix: "set log_repo.path to the log repo's absolute path, such as ~/" + filepath.Base(p),
		})
	}
	return ups
}
