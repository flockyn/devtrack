<h1 align="center">DevTrack</h1>

<p align="center">
  <strong>Turns your Git activity into a written work log: hooks record it, an AI writes it up, and you own the log.</strong>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/Go-single%20binary-00ADD8.svg" alt="Go: single binary"></a>
  <img src="https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-555.svg" alt="Linux, macOS, Windows">
</p>

<p align="center">
  <a href="#about-devtrack">About</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#installation">Installation</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#recording-work-git-cant-see">Manual entries</a> ·
  <a href="#configuration">Configuration</a> ·
  <a href="#plugins">Plugins</a> ·
  <a href="#privacy">Privacy</a>
</p>

## About DevTrack

DevTrack records what you do in Git while you work, and once a day writes it into a log file in a Git repository you
own. It looks up the related merge and pull requests, has an AI merge the day into your log while keeping anything
you wrote by hand, and sends the result where you want it.

- **No per-repo setup**: Git hooks apply only to the folders you choose and leave every other repository alone.
- **Your existing hooks keep working**: DevTrack runs each repository's own hooks first and passes their result on.
- **Works offline**: events are stored locally during the day and pushed once, on your schedule.
- **Work Git can't see**: meetings, testing support, blockers and plans, added from the terminal or Telegram.
- **Your format**: the report template and the AI prompt are files you can change.
- **Pluggable**: GitLab and GitHub; Anthropic, OpenAI-compatible APIs and Ollama; Telegram, Google Drive, webhooks.
- **One binary**: Linux, macOS and Windows, amd64 and arm64.

## How it works

```mermaid
flowchart LR
    G["git commit / checkout<br/>merge / push"] -->|hooks, only in your folders| S[(Local event store)]
    A["devtrack add"] --> S
    S -->|every working day| L["Look up MRs / PRs"]
    L --> P["Push events<br/>to your log repo"]
    P --> M["AI merges the day<br/>into your log"]
    M --> T[Telegram]
    M --> D["Google Drive (.docx)"]
    M --> W[Webhook / file]
```

If a code host is only reachable over a VPN, DevTrack waits for it and asks you on Telegram to connect, with a button
to skip the lookup for the day.

The daily summary can run on your machine (`local` mode) or on your own n8n instance (`remote` mode), using the same
template and prompt from your log repository. The n8n workflows and their setup are in [`deploy/n8n`](deploy/n8n).

## Installation

**Linux and macOS**

```bash
curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash
```

**Windows** (PowerShell)

```powershell
iwr https://flockyn.github.io/devtrack/install.ps1 | iex
```

Both scripts verify the download against the release checksums. To install a specific version, set
`DEVTRACK_VERSION` (for example `DEVTRACK_VERSION=v0.1.0`).

**Package managers**

```bash
brew install flockyn/tap/devtrack           # macOS, Linux
scoop bucket add flockyn https://github.com/flockyn/scoop-bucket
scoop install devtrack                       # Windows
```

`.deb` and `.rpm` packages are attached to every [release](https://github.com/flockyn/devtrack/releases).

**From source** (Go 1.27.4 or later)

```bash
go install github.com/flockyn/devtrack@latest
```

DevTrack needs Git 2.13 or later. On Windows it uses the `sh` that comes with Git for Windows.

## Quick start

```bash
devtrack init      # write ~/.config/devtrack/config and open it in your editor
devtrack install   # set up the Git hooks and the daily schedule
devtrack doctor    # check the whole setup
```

Then work as usual. To see what was recorded and what will be written:

```bash
devtrack status                    # today's events and the next scheduled run
devtrack report preview            # the day's section, without committing anything
devtrack daily                     # run the daily summary now
devtrack convert docx <report.md>  # a Word copy of a report, next to it unless -o says otherwise
devtrack archive --year 2025 --dry-run  # what the year-end archive would zip and remove
```

`devtrack` on its own opens the Today view: the day's entries and Git events,
`←`/`→` to change day, `↑`/`↓` to select an entry, `a` to add one in a form,
`i` to quick-add one line, `e` and `d` to edit or delete the selected manual
entry, `p` to preview the day's section (without the LLM), `r` to run `daily`
for that day, `s` for the status, `?` for help and `q` to quit. `--no-tui` prints the help instead, and `NO_COLOR` turns
off its colors.

## Recording work Git can't see

```bash
devtrack add "Support tokenization testing on preprod" --time 09:00-12:00
devtrack add "Sprint planning" --kind meeting --time 10:00-11:00
devtrack add "Waiting for DB access from infra" --kind blocker
devtrack add "Finish the refund flow" --kind next
devtrack add                                  # open the entry form in the terminal
devtrack add --editor                         # open $EDITOR, one entry per line
devtrack list
devtrack rm <id>
```

Kinds are `work` (default), `meeting`, `blocker` and `next`. `--project` ties an entry to a repository; meetings
without one are grouped under their own heading. Running `devtrack` with no arguments opens a terminal UI for the day.

With a Telegram output, `devtrack install` also runs `devtrack bot` as a service. In your chat it answers `/today`,
`/week`, `/status` and `/add <text>`, which takes the same text as `devtrack add`, such as
`/add @ Sprint planning 10:00-11:00`.

With a Google Drive output, run `devtrack auth gdrive` once to sign in with your own Google OAuth client (a desktop
app client). DevTrack asks only for the files it makes, and keeps one file per report period in the output's folder,
updated with each run.

## Configuration

DevTrack reads one TOML file: `~/.config/devtrack/config` on Linux and macOS, `%APPDATA%\devtrack\config` on Windows.
It may hold secrets, so DevTrack refuses to run if other users can read it. Any secret can instead be read from an
environment variable with `env:NAME`.

```toml
version    = 1
timezone   = "Europe/Berlin"
identities = ["you@example.com"]

[collect]
roots = ["~/code"]

[schedule]
days = ["mon", "tue", "wed", "thu", "fri"]
time = "17:00"

[log_repo]
path   = "~/worklog"
remote = "git@github.com:you/worklog.git"

[[hosts]]
type  = "github"
token = "env:GITHUB_TOKEN"

[llm]
provider = "anthropic"
model    = "claude-sonnet-5-5"
api_key  = "env:ANTHROPIC_API_KEY"

[[outputs]]
type    = "telegram"
token   = "env:TELEGRAM_BOT_TOKEN"
chat_id = 123456789
```

`devtrack config validate` checks the file and `devtrack config show` prints it with secrets masked.

## Plugins

| Kind | Built in |
|---|---|
| Code hosts | `gitlab` (including self-hosted), `github` (including Enterprise) |
| LLMs | `anthropic`, `openai` (any OpenAI-compatible API), `ollama` |
| Outputs | `gitrepo`, `telegram`, `gdrive`, `webhook`, `file` |
| Report formats | `weekly-days` (one file per ISO week, a section per day), `daily` |

## Privacy

DevTrack records metadata only: repository, branch, commit subject, SHA and the type and time of each Git operation.
It never reads source code or diffs. Events are recorded only for the email addresses you list and only inside your
configured folders, and redaction rules can mask text before anything leaves your machine. Your log lives in a
repository you control.

## Updating

```bash
devtrack update
```

`update` stays within your installed major version; pass `--major` to move to the next one. Installs made with
Homebrew, Scoop or a system package are updated with that package manager instead. When `devtrack install` runs
the bot as a service, `update` restarts it on the new binary.

## Development

DevTrack needs Go 1.27.4 or later (the version in `go.mod`). Install the tools once; they go into `./bin`:

```bash
make tools   # goreleaser, goimports, mockery and golangci-lint (built with your Go, version pinned in the Makefile)
```

Then, for each change:

```bash
make fmt     # goimports and gofmt -s, rewriting files in place
make lint    # golangci-lint run ./...
make test    # go test -race ./...
make build   # build ./bin/devtrack for the current OS
```

Other targets:

- `make all` runs `fmt`, `lint`, `test` and `build` in that order.
- `make test-coverage` runs the tests with coverage into `coverage.txt` and prints a per-function summary.
- `make mocks` regenerates the mocks with mockery from `.mockery.yml`.
- `make check` validates `.goreleaser.yaml` with `goreleaser check`.
- `make dist` builds snapshot release archives for every platform into `dist/`.
- `make clean` removes `./bin/devtrack`, `dist/` and the coverage files.

CI runs `go vet ./...` and `go test -race ./...` on Linux, macOS and Windows, golangci-lint, ShellCheck on
`docs/install.sh` and PSScriptAnalyzer on `docs/install.ps1`, and checks that the pull request title starts with the
target branch. To run the same checks locally:

```bash
go vet ./... && make lint test
shellcheck docs/install.sh
pwsh -Command 'Invoke-ScriptAnalyzer -Path docs/install.ps1'
```

## Contributing

Bug reports and pull requests are welcome on the [issue tracker](https://github.com/flockyn/devtrack/issues).
Pull requests target the release branch they belong to (currently `0.x`), and their titles start with it, for example
`[0.x] Add Gitea code host`.

## License

DevTrack is open-source software licensed under the [MIT license](LICENSE).
