package config

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/test/fixtures"
)

func TestUpgradesExplainsARelativeLogRepoPath(t *testing.T) {
	got := Upgrades([]byte("version = 1\n[log_repo]\npath = \"worklog\"\n"))

	assert.Equal(t, []Upgrade{{
		Key:    "log_repo.path",
		Detail: `log_repo.path "worklog" is relative, which v0.1 accepted; since v0.2.0 it must be absolute or start with ~/`,
		Fix:    "set log_repo.path to the log repo's absolute path, such as ~/worklog",
	}}, got)
}

func TestUpgradesFindsNoneInACurrentConfig(t *testing.T) {
	assert.Empty(t, Upgrades(fixtures.V1(t, "config.toml")))
	assert.Empty(t, Upgrades([]byte("version = 1\n")))
	assert.Empty(t, Upgrades([]byte("not toml [")))
}
