// Package platform holds everything that differs between Linux, macOS and Windows:
// paths, file locks, permissions and schedulers.
//
// When DEVTRACK_HOME is set, config/, data/ and state/ live under it. Otherwise
// Windows uses %APPDATA%\devtrack for config and %LOCALAPPDATA%\devtrack\{data,state},
// and every other OS, macOS included, uses the XDG base directories.
package platform
