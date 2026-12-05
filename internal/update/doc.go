// Package update replaces the running binary with a newer release.
//
// It lists the releases from the GitHub releases API and picks the newest one
// in the running major version, or in any major with --major. Drafts are
// skipped. Prereleases are skipped unless the running version is itself a
// prerelease: whoever runs a release candidate wants the next one, and nobody
// else should get one. Versions compare as semver, so v0.3.0-rc.2 is older
// than v0.3.0-rc.10, which is older than v0.3.0. A build that is not a
// release, such as "dev", has no version to compare and is not updated.
//
// The download mirrors the install scripts: the release's
// devtrack_<os>_<arch>.tar.gz (.zip on Windows) must match its sha256 in
// checksums.txt. The binary is written to a temporary file next to the
// running one and renamed over it, so the path never holds a partial file and
// the Git hooks, which call that absolute path, keep working. Windows cannot
// replace a running binary, so there it is first renamed to devtrack.exe.old,
// which the next start or update removes.
//
// A binary under a Homebrew Cellar or Caskroom, a Scoop apps folder or /usr/bin
// belongs to a package manager, so Run returns the command to run instead of
// replacing it. Only deb and rpm packages put devtrack in /usr/bin (the install
// scripts never do), so the path alone tells them apart without asking dpkg or rpm.
//
// The CLI sends GITHUB_TOKEN as a bearer token when it is set, and reads the
// API URL from DEVTRACK_UPDATE_URL, which only tests set, to use a fake
// release server.
package update
