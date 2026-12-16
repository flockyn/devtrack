# Configuration
<!-- {% raw %} -->

DevTrack reads one TOML file. This guide describes every key; [`examples/config`](https://github.com/flockyn/devtrack/blob/main/examples/config)
is the same reference as a commented file you can copy.

## The file

| System | Path |
|---|---|
| Linux, macOS | `~/.config/devtrack/config` (`$XDG_CONFIG_HOME/devtrack/config` when that is set) |
| Windows | `%APPDATA%\devtrack\config` |
| Any, with `DEVTRACK_HOME` set | `$DEVTRACK_HOME/config/config` |

`config.toml` in the same folder is read when there is no `config`. The global `--config <file>` flag reads another
file instead.

`devtrack init` writes a short commented starter, readable only by you, and opens it in `$EDITOR` (`--no-edit` skips
that). It does not overwrite an existing file.

```bash
devtrack config validate   # check the file and the env: references in it
devtrack config show       # print it with defaults filled in and secrets masked
devtrack config edit       # change it in the terminal UI's Settings screen
```

Every problem is reported at once, as `file:line: key: message`. Unknown keys are errors, so a typo never passes
silently.

### Settings

`devtrack config edit`, or `c` in the Today view, opens Settings: the sections of this guide on the left and the
selected section's keys on the right, each with its value, or its default dimmed when it is not set, and a one-line
description. The file stays the source of truth; editing it by hand keeps working.

- `↑` `↓` select a key, and `tab` `shift+tab` the next or previous section.
- `enter` edits the key: text, a number, a list (`a` adds a line, `d` removes it, `K` `J` move it),
  `collect.aliases` as `path = name` lines, or the days to run. An alias line splits at its last `=`; quote a path
  that holds ` = `, as in `"~/code/a = b" = name`. Empty lines are dropped. `ctrl+s` in a text input sets it, then
  saves.
- `space` turns an on/off key on or off, or moves a choice such as `pipeline.mode` to its next value.
- `x` removes the key from the file, so its default applies.
- `a` adds a code host, output or diff override, of the kind you choose; `D` removes the selected one, or, on the
  LLM's `provider` row, the `[llm]`.
- `n` goes to the next problem, `ctrl+s` saves, and `esc` goes back; with unsaved changes it asks to save, discard
  or stay. So does a first `ctrl+c`; a second one quits.

Each value is checked as it is typed, with the same rules as `config validate`. A new code host or output asks for its
required keys. Secrets are never shown: a key marked *secret* below shows as `********` or as its `env:NAME`, and
editing one asks for a new value or an `env:NAME` reference, flagged when the variable is not set in your shell.

Saving changes only the values that changed, in place: comments, key order, blank lines and anything Settings doesn't
show stay as they were, and a new key goes at the end of its table, indented like its neighbours, with the file's
line endings. Removing an entry also removes the comments right above and after it. Saving checks the whole new file
as `config validate` does, except that an `env:` reference to an unset variable is flagged rather than refused; with
a problem nothing is written and each problem shows next to its key. The file is replaced atomically, through a
symlink to its target, keeping your permissions but never group or other access. If the file changed on disk since
Settings opened it, saving asks before overwriting it. The Today view uses the saved config at once: its time zone,
aliases, redaction, schedule and archive. After a change to `timezone`, `collect.roots` or `[schedule]`, or one that
makes `devtrack install` start the Telegram bot (`pipeline.mode` set to local, or a Telegram output added), Settings
offers to run `devtrack install`, which those take effect with.

### Secrets

The file may hold tokens and API keys, so DevTrack refuses to read it when other users can: on Linux and macOS run
`chmod 600` on it; on Windows it must be readable only by you. Any secret can instead be `"env:NAME"`, read from the
environment variable `NAME` when it is used. `devtrack config validate` reports references to unset variables.

Keys marked *secret* below accept `env:NAME`; `config show` masks the others.

### Other files

Besides the config file DevTrack keeps data and state of its own:

| System | Events (data) | Checkpoints, locks, tokens (state) |
|---|---|---|
| Linux, macOS | `~/.local/share/devtrack` | `~/.local/state/devtrack` |
| Windows | `%LOCALAPPDATA%\devtrack\data` | `%LOCALAPPDATA%\devtrack\state` |
| Any, with `DEVTRACK_HOME` | `$DEVTRACK_HOME/data` | `$DEVTRACK_HOME/state` |

`XDG_DATA_HOME` and `XDG_STATE_HOME` are honoured on Linux and macOS. On Windows, `%APPDATA%` may be synced to a
domain server with a roaming profile; set `DEVTRACK_HOME`, or use `env:` secrets, to keep secrets off it.

## Reference

Paths may start with `~/`. Times are `HH:MM` in `timezone`.

### Top level

| Key | Default | Meaning |
|---|---|---|
| `version` | required | Config format version. Must be `1`. |
| `timezone` | the system's | IANA time zone, such as `"Europe/Berlin"`, for day and week boundaries and the schedule. |
| `identities` | none | Email addresses whose Git activity is recorded, compared without case. With none, no Git event is recorded. |

### `[collect]`

Which repositories are tracked.

| Key | Default | Meaning |
|---|---|---|
| `roots` | none | Folders whose repositories are tracked. `devtrack install` adds the hooks for each; run it again after changing this. |
| `exclude` | none | Glob patterns of repositories to leave out. `**` matches any number of folders; a pattern that matches a parent folder excludes everything below it. |
| `aliases` | none | A table of repository path = display name. Other repositories are named after their folder. |

```toml
[collect]
roots   = ["~/code"]
exclude = ["~/code/sandbox/**"]

[collect.aliases]
"~/code/shop-api" = "shop"
```

### `[collect.redaction]`

| Key | Default | Meaning |
|---|---|---|
| `enabled` | `false` | Mask matches of `patterns` before an event is stored: in commit subjects, branch and ref names, and the text of manual entries. Matches become `[REDACTED]`. |
| `patterns` | none | Regular expressions ([Go syntax](https://pkg.go.dev/regexp/syntax)), such as `'(?i)customer-\d+'`. |

### `[schedule]`

When `devtrack daily` runs. `devtrack install` registers it with the system scheduler; run it again after changing
this section.

| Key | Default | Meaning |
|---|---|---|
| `days` | `["mon", "tue", "wed", "thu", "fri"]` | Days to run, from `mon` to `sun`. |
| `time` | `"17:00"` | Time to run. |
| `wait_deadline` | `"19:00"` | How long a run waits for a code host with `requires_vpn` that is not reachable; then it goes on without that host. Must be later than `time`. Empty means no wait: an unreachable host is skipped at once. |

Work done after a day's run, such as a commit at 21:00 or a note added in the evening, lands on that day's report at
the next run. Before its own day, each run rebuilds, oldest first, every day of the last 7 whose events changed after
its events were read for its report, and logs `catch-up: <day> changed after its report`. The rebuilt report is
committed to the log repo and sent to the outputs again. A day whose report didn't go out is tried again at the next
run; a failed optional step, such as the lookup, doesn't count. A day that was never reported, such as a weekend
outside `days`, or a day of an archived year, is not rebuilt. A code host with `requires_vpn` that you skip, or that
is still unreachable at `wait_deadline`, is skipped at once for the run's other days: you are asked and kept waiting
once per run.

### `[log_repo]`

The Git repository your log is written to. Create it (empty is fine) on any Git server; DevTrack clones it into
`path` when nothing is there.

| Key | Default | Meaning |
|---|---|---|
| `path` | none | Local clone, an absolute path or one starting with `~/`. A clone already there must have `remote` as its `origin`. |
| `remote` | none | The repository's URL, such as `git@example.com:you/worklog.git`. Pushing uses your own Git credentials. |

### `[report]`

| Key | Default | Meaning |
|---|---|---|
| `format` | `"weekly-days"` | `weekly-days` (one file per ISO week, a section per day), `daily` (one file per day), or the path of a template directory. |
| `prompt` | `"default"` | `default` for the built-in prompt, or the path of a prompt file. |
| `filename` | per format | File name pattern in the log repo. Required with a template directory. |

The defaults are `logs/{{.ISOYear}}/{{.ISOYear}}_W{{.ISOWeek}}_{{.Monday}}-{{.Friday}}.md` for `weekly-days`, which
gives `logs/2026/2026_W01_Dec_29-Jan_02.md`, and `logs/{{.ISOYear}}/{{.Date}}.md` for `daily`. A pattern is a Go template with these
fields:

| Field | Value | Example |
|---|---|---|
| `{{.ISOYear}}` | ISO week-year | `2026` |
| `{{.ISOWeek}}` | ISO week, two digits | `01` |
| `{{.Monday}}`, `{{.Friday}}` | the week's Monday and Friday | `Dec_29`, `Jan_02` |
| `{{.Date}}` | the date | `2025-12-29` |
| `{{.Year}}` | calendar year of the date | `2025` |
| `{{.Weekday}}` | weekday name | `Monday` |

Use `.ISOYear` next to `.ISOWeek`: the calendar year is wrong for weeks that cross a new year.

A template directory holds two Go templates: `file.md.tmpl` renders a new report file, and `day.md.tmpl` renders one
day's section, which must start with `## {{.Heading}}`. The built-in ones are in
[`internal/report/templates`](https://github.com/flockyn/devtrack/tree/main/internal/report/templates) and make a good
starting point; so is the [built-in prompt](https://github.com/flockyn/devtrack/blob/main/internal/report/templates/prompt.md).

### `[pipeline]`

| Key | Default | Meaning |
|---|---|---|
| `mode` | `"local"` | `local`: `devtrack daily` writes the report and sends it. `remote`: it pushes the day and calls a webhook, and n8n does the rest. See [Remote mode](remote-mode.md). |

### `[pipeline.remote]`

Used in remote mode only.

| Key | Default | Meaning |
|---|---|---|
| `webhook` | none | The n8n daily webhook, such as `https://n8n.example.com/webhook/devtrack/daily`. Required in remote mode. VPN decisions are polled from its sibling path, `.../devtrack/decision`. |
| `secret` | none | *Secret.* Signs every request in the `X-DevTrack-Signature` header. |
| `trigger` | `"webhook"` | What starts the report after the push. `webhook`: `devtrack daily` calls the webhook. `push`: it skips the call, and the log repo's push webhook starts the report in n8n. With `push` every daily run makes a commit, an empty one when nothing changed, so the report always starts. Use `push` when your machine may reach the log repo but not n8n at run time (a VPN's DNS, a captive portal, a firewall), or when you want a later push of late work to make that day's report again. It needs the repo webhook set up as in the [n8n README](https://github.com/flockyn/devtrack/blob/main/deploy/n8n/README.md#start-the-report-from-the-log-repos-push). `webhook` is still required: VPN decisions use its sibling path. |
| `drive` | `"docx"` | The format of the copy n8n puts in the Drive folder: `docx`, `pdf`, `odt`, `rtf`, `html` or `txt` (Google exports it), `gdoc` (a Google Doc, kept as it is) or `md` (the report file as it is). Google converts the report, so its layout can differ from local mode's `.docx`. It is pushed with the report settings in `.devtrack/report.toml`, so changing it needs no change in n8n. |

### `[archive]`

The year-end archive. See [Year-end archive](#year-end-archive) below.

| Key | Default | Meaning |
|---|---|---|
| `enabled` | `true` | Archive the previous year from the daily run once it is due. `devtrack archive --year` works either way. |
| `grace` | `"7d"` | Wait after the year's last ISO week ends: days (`"7d"`) or a Go duration (`"36h"`). |
| `name` | `"archive/{{.Year}}.zip"` | Path of the zip in the log repo, a pattern like `report.filename`. |
| `include` | `["logs", "events"]` | What goes in: `logs` (report files, by ISO year) and `events` (day files, by calendar year). |
| `remove_originals` | `true` | Delete the archived files from the log repo once the zip is verified. Git history keeps them. |
| `send_to_outputs` | `true` | Hand the zip to outputs that take it: `gdrive` uploads it, `telegram` sends a one-line summary. |
| `local_retention` | `0` | Days to keep the local copies of events of archived years once the log repo has them; `0` deletes them. Unpushed days always stay. |

### `[diffs]`

What the report may learn of each commit's changes, beyond its subject. The hook records it on this machine, filtered
there, and the push sends it to the log repo, where the report's LLM reads it. Off by default; read the
[privacy guide](privacy.md#commit-changes) before turning it on.

| Key | Default | Meaning |
|---|---|---|
| `mode` | `"off"` | `off` records nothing. `stats` records the commit message body and each changed file's path with its added and removed line counts. `lines` records `stats` plus the changed lines, without context lines, after the filters. |
| `max_lines` | `400` | Changed lines kept per commit. A commit with more is recorded as `stats`. |
| `exclude` | `[]` | Path globs, relative to the repo, whose files keep only their path and counts, besides the built-in ones. A pattern without `/` matches a file name in any folder; `**` matches any number of folders. |
| `strict` | `false` | `true` drops all lines of a file the secret filter finds anything in, and marks it `skipped: "secret"`, instead of masking the match. |
| `override` | `[]` | `[[diffs.override]]` tables, each with `mode` and either `path`, a folder glob of repos such as `"~/code/oss/**"`, or `host`, the code host of the repo's origin such as `"gitlab.example.com"`. The most specific match sets the repo's mode: a `path` before a `host`, and the longer `path` of two. |

### `[[hosts]]`

Code hosts, to look up the merge and pull requests of the day's branches. Add one table per host. A host is asked
only about branches pushed to remotes on it.

#### `type = "gitlab"`

GitLab, self-hosted or gitlab.com.

| Key | Default | Meaning |
|---|---|---|
| `type` | | `"gitlab"` |
| `url` | required | Base URL, such as `https://gitlab.example.com`. |
| `token` | required | *Secret.* A personal access token with `read_api`. |
| `requires_vpn` | `false` | The host is only reachable over a VPN: when it is not reachable, wait for it until `schedule.wait_deadline`. With a Telegram output you are asked there whether to keep waiting or skip it. |
| `ssl_verify` | `true` | `false` skips the certificate check, for a server whose certificate cannot be verified. The token is then sent to whoever answers. |
| `mine` | `false` | `true` also looks up the merge requests you opened, merged, closed, reviewed or approved that day, whatever the branch, such as those you merged in the web UI. Needs `read_api`. See [Plugins](plugins.md#your-own-requests). |

#### `type = "github"`

github.com or GitHub Enterprise Server.

| Key | Default | Meaning |
|---|---|---|
| `type` | | `"github"` |
| `url` | github.com | Base URL of GitHub Enterprise Server, such as `https://github.example.com`. Leave it out for github.com. |
| `token` | required | *Secret.* A token that can read the repositories' pull requests and checks. |
| `requires_vpn` | `false` | As for GitLab. |
| `ssl_verify` | `true` | As for GitLab. |
| `mine` | `false` | As for GitLab, for pull requests. The token needs `repo`, or for a fine-grained token "Pull requests: read". |

### `[llm]`

The model that writes the daily summary in local mode. Without an `[llm]` section the report is the plain list of the
day's data, without an AI.

#### `provider = "anthropic"`

| Key | Default | Meaning |
|---|---|---|
| `provider` | | `"anthropic"` |
| `model` | `claude-sonnet-5-5` | Model name. |
| `api_key` | required | *Secret.* Anthropic API key. |
| `base_url` | `https://api.anthropic.com` | API URL. |
| `language` | the prompt's | Language to write the report in, such as `"English"`. |

#### `provider = "openai"`

OpenAI's Chat Completions API and servers that copy it, such as OpenRouter, Groq, vLLM and LM Studio.

| Key | Default | Meaning |
|---|---|---|
| `provider` | | `"openai"` |
| `model` | `gpt-4o-mini` | Model name. |
| `api_key` | none | *Secret.* Sent as a Bearer token; left out when empty. |
| `base_url` | `https://api.openai.com/v1` | The URL `/chat/completions` lives under. |
| `language` | the prompt's | As for Anthropic. |

#### `provider = "ollama"`

| Key | Default | Meaning |
|---|---|---|
| `provider` | | `"ollama"` |
| `model` | `llama3.2` | Model name. |
| `api_key` | none | *Secret.* Not sent; Ollama needs no key. |
| `base_url` | `http://localhost:11434` | Ollama's URL. |
| `language` | the prompt's | As for Anthropic. |

### `[[outputs]]`

Where the report goes besides the log repo, which always gets it. Add one table per output. See
[Plugins](plugins.md) for what each one sends.

#### `type = "telegram"`

| Key | Default | Meaning |
|---|---|---|
| `type` | | `"telegram"` |
| `token` | required | *Secret.* The bot's token, from @BotFather. |
| `chat_id` | required | The chat to send to and answer, a number. |
| `base_url` | `https://api.telegram.org` | Bot API URL. |

#### `type = "gdrive"`

| Key | Default | Meaning |
|---|---|---|
| `type` | | `"gdrive"` |
| `folder` | My Drive | Folder path, a pattern like `report.filename`, such as `Activity/{{.ISOYear}}`. Folders are made when missing. |
| `format` | `"docx"` | `docx` (a Word copy) or `md`. |
| `client_id` | required | Your Google OAuth client's id (a desktop app client). |
| `client_secret` | required | *Secret.* That client's secret. Run `devtrack auth gdrive` once to sign in. |

#### `type = "webhook"`

| Key | Default | Meaning |
|---|---|---|
| `type` | | `"webhook"` |
| `url` | required | URL to POST the report to as JSON. |
| `secret` | none | *Secret.* Signs the body in the `X-DevTrack-Signature` header. |

#### `type = "file"`

| Key | Default | Meaning |
|---|---|---|
| `type` | | `"file"` |
| `path` | required | Folder to copy the report file into, such as one a sync client keeps. |

## Year-end archive

Once a year is over, its report files and event files are zipped into the log repo as `archive/<year>.zip`. The
daily run does it once the year's last ISO week (the one with 28 December) has ended and `grace` has passed; to do it
by hand:

```bash
devtrack archive --year 2025 --dry-run   # list what would be zipped and removed
devtrack archive --year 2025
```

The zip is reopened and every file checked against its original's SHA-256 before anything is removed. The commit is
`chore: archive <year>`. A year whose zip exists is left alone.

The zip is then the only copy of the year. The event sync leaves its days out, so they never come back under
`events/<year>/`. Adding, editing or removing a note on one of its days is refused, as is `devtrack daily --date` on
one of them:

```text
2025 is archived in archive/2025.zip; notes for it can no longer change
```

The local copies of the year's days go once the log repo holds them and they are older than `local_retention` days;
the daily run deletes the ones that outlive it later.

## Changing the report

Before relying on a new format or prompt, look at the result without committing anything:

```bash
devtrack report preview                     # today's section, merged by the LLM
devtrack report preview --date 2026-12-01   # another day
```
<!-- {% endraw %} -->
