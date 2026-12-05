# Install

DevTrack is one binary for Linux, macOS and Windows, on amd64 and arm64. It needs Git 2.13 or later. On Windows it
runs its hooks with the `sh` that comes with [Git for Windows](https://gitforwindows.org).

## One-line install

**Linux and macOS**

```bash
curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash
```

**Windows** (PowerShell)

```powershell
iwr https://flockyn.github.io/devtrack/install.ps1 | iex
```

The scripts download the archive for your system and `checksums.txt` from the
[latest release](https://github.com/flockyn/devtrack/releases), check the SHA-256, and install the `devtrack` binary:
to `/usr/local/bin` on Linux and macOS (with `sudo` only when that folder is not writable), and to
`$HOME\.devtrack\bin` on Windows, which is added to your user `PATH`. No GitHub token is needed.

Options, as environment variables:

| Variable | Default | Meaning |
|---|---|---|
| `DEVTRACK_VERSION` | latest | Version to install, such as `v0.1.0`. |
| `DEVTRACK_INSTALL_DIR` | `/usr/local/bin`, `$HOME\.devtrack\bin` | Folder for the binary. |
| `DEVTRACK_REPO` | `flockyn/devtrack` | GitHub repository to download from. |
| `DEVTRACK_DOWNLOAD_URL` | `https://github.com/$DEVTRACK_REPO/releases` | Base URL of the releases, for a mirror. |

```bash
curl -fsSL https://flockyn.github.io/devtrack/install.sh | DEVTRACK_VERSION=v0.1.0 DEVTRACK_INSTALL_DIR="$HOME/.local/bin" bash
```

```powershell
$env:DEVTRACK_VERSION = "v0.1.0"; iwr https://flockyn.github.io/devtrack/install.ps1 | iex
```

## From a release with `gh`

Each release has an archive per system, named `devtrack_<os>_<arch>.tar.gz` (`.zip` on Windows), and
`checksums.txt`. With the [GitHub CLI](https://cli.github.com):

```bash
gh release download --repo flockyn/devtrack --pattern 'devtrack_linux_amd64.tar.gz' --pattern checksums.txt
sha256sum --check --ignore-missing checksums.txt   # macOS: shasum -a 256 --check --ignore-missing checksums.txt
tar -xzf devtrack_linux_amd64.tar.gz devtrack
sudo install devtrack /usr/local/bin/
```

Use `darwin` for macOS and `arm64` for ARM machines. On Windows:

```powershell
gh release download --repo flockyn/devtrack --pattern 'devtrack_windows_amd64.zip' --pattern checksums.txt
(Get-FileHash devtrack_windows_amd64.zip -Algorithm SHA256).Hash   # compare with the line in checksums.txt
Expand-Archive devtrack_windows_amd64.zip -DestinationPath "$HOME\.devtrack\bin"
```

Then add `$HOME\.devtrack\bin` to your `PATH`. Add `--tag v0.1.0` to `gh release download` for a specific version.
The same files can be downloaded from the [releases page](https://github.com/flockyn/devtrack/releases).

## Package managers

Each release has `.deb` and `.rpm` packages for amd64 and arm64. They install the binary to `/usr/bin/devtrack`, a
path the hooks can rely on, and run nothing on install: run `devtrack init` and `devtrack install` afterwards as
usual. While the repository is private, download them with the [GitHub CLI](https://cli.github.com):

**Debian and Ubuntu**

```bash
gh release download --repo flockyn/devtrack --pattern 'devtrack_*_amd64.deb'
sudo apt install ./devtrack_*_amd64.deb
```

**Fedora, RHEL and openSUSE**

```bash
gh release download --repo flockyn/devtrack --pattern 'devtrack-*.x86_64.rpm'
sudo dnf install ./devtrack-*.x86_64.rpm   # openSUSE: sudo zypper install ./devtrack-*.x86_64.rpm
```

On ARM machines use `arm64` for the `.deb` and `aarch64` for the `.rpm`.

**Homebrew** (macOS and Linux), available from v1.0:

```bash
brew install --cask flockyn/tap/devtrack
```

**Scoop** (Windows), available from v1.0:

```powershell
scoop bucket add flockyn https://github.com/flockyn/scoop-bucket
scoop install flockyn/devtrack
```

A package manager updates what it installed: `devtrack update` prints the command to run instead, such as
`brew upgrade devtrack`, `scoop update devtrack` or `sudo apt install --only-upgrade devtrack`.

## From source

With Go 1.27.4 or later:

```bash
go install github.com/flockyn/devtrack@latest
```

A binary built this way reports its version as `dev`, and `devtrack update` cannot update it; run `go install` again
instead. To build a binary that knows its version, clone the repository and run `make build`, which writes
`bin/devtrack`.

## Set up

```bash
devtrack init      # write a starter config and open it in your editor
```

Fill in at least:

- `identities`: the email addresses you commit with;
- `collect.roots`: the folders that hold the repositories to track;
- `log_repo`: a Git repository for the log (create an empty private one) and where to clone it.

Add a code host, an LLM and outputs when you want them; without an LLM the report is the plain list of the day's
data. [Configuration](configuration.md) describes every key, and `devtrack config validate` checks the file.

```bash
devtrack install   # add the Git hooks and schedule the daily run
devtrack doctor    # check the config, Git, the hooks and the event store
```

`devtrack install` adds an `includeIf` section per root to your global Git config, so the hooks apply only to
repositories under your roots. Each hook runs the repository's own hook first and keeps its exit code. Repositories
that use husky set their own `core.hooksPath`, which wins, so nothing is recorded there; `devtrack doctor` lists them.

It then schedules `devtrack daily` on the days and at the time in `[schedule]`:

| System | Scheduler |
|---|---|
| Linux | a systemd user timer, or a crontab line where systemd user sessions are not available |
| macOS | a LaunchAgent |
| Windows | a Task Scheduler task, `devtrack-daily`, that runs while you are logged on |

A run missed while the machine was off or asleep starts when it is back (cron does not do this, but the next run
catches up on the days it missed). With a Telegram output in local mode, `install` also keeps `devtrack bot` running
as a service.

Run `devtrack install` again after moving the binary or changing `[schedule]` or `collect.roots`.

## Check it works

Make a commit in a repository under one of your roots, then:

```bash
devtrack status           # today's events and the next scheduled run
devtrack report preview   # the day's section as the run would write it, without committing
devtrack daily            # run the day now: push the events, write and send the report
```

`devtrack` on its own opens the Today view; see [Manual entries](manual-entries.md).

## Update

```bash
devtrack update
```

`update` downloads the newest release in your installed major version, checks it against the release's checksums,
and replaces the binary in place, so the hooks keep working. `--major` also moves to a newer major version. A
prerelease build also takes newer prereleases. When `devtrack install` runs the bot as a service, `update` restarts it
on the new binary. Set `GITHUB_TOKEN` if you hit GitHub's rate limit.

## Uninstall

```bash
devtrack uninstall                    # remove the includeIf sections, the hooks, the schedule and the bot
devtrack uninstall --keep-data=false  # also delete the recorded events
```

Then delete the binary, or remove the package with your package manager (`sudo apt remove devtrack`,
`sudo dnf remove devtrack`, `brew uninstall --cask devtrack`, `scoop uninstall devtrack`), and the config file if you
no longer need it.
