# File and wire formats

<!-- {% raw %} -->

This guide lists every file and message format DevTrack reads or writes that you, your scripts or another machine
may depend on. From v1.0 they are stable: a 1.x release only adds to them (a new key, field, event type, command or
flag), and anything that would change or remove one waits for 2.0. A sample of each format as v1.0 writes it is kept
under [`test/fixtures/v1`](https://github.com/flockyn/devtrack/tree/main/test/fixtures/v1), and the tests fail if a
later release can no longer read it.

## Versions and what readers do

| Format | Version | Unknown keys or fields | A newer version |
|---|---|---|---|
| Config file | `version = 1` | an error, so a typo is caught | refused: "config version 2 is newer than this devtrack reads (1); update devtrack" |
| Events (`DD.jsonl`) | `"v": 1` on every line | ignored | refused with the same message; nothing is skipped silently |
| Change records (`DD.changes.json`) | `"v": 1` | ignored | refused with the same message, so the file is never rewritten as version 1 |
| Remote mode webhook body | `"v": 1` | ignored by the shipped n8n workflows | refused by them with `400` |
| Everything else | none | — | — |

An event of an unknown type, a line that is not JSON and an event of version 0 are skipped, so a day file stays
readable when a later 1.x adds an event type.

## Config file

The TOML file described in the [configuration guide](configuration.md), with `version = 1` at the top. Every key there
is part of the format; `devtrack config validate` checks a file. A config that an earlier 0.x accepted but this
release does not is explained by `devtrack doctor`, which names the key, what changed and since which version, and how
to fix it.

## Events

Git activity and manual entries are stored as JSON Lines: one event per line, appended only, LF line endings (CRLF is
read too). The local store keeps them in the data folder as `events/YYYY/MM/DD.jsonl`, the calendar day in your time
zone, and the log repo holds the same files.

```json
{"v":1,"id":"45ae280b45eb2541","type":"commit","time":"2026-12-01T09:30:00+07:00","device":"laptop","repo":"shop","remote":"git@example.com:team/shop.git","branch":"feature/login","sha":"0123456789abcdef0123456789abcdef01234567","subject":"Add login form","author":"you@example.com"}
{"v":1,"id":"9f4bfffc28273659","type":"note","time":"2026-12-01T10:00:00+07:00","device":"laptop","kind":"meeting","text":"Sprint planning","time_from":"10:00","time_to":"11:00","project":"shop"}
```

| Field | Meaning |
|---|---|
| `v` | format version, `1` |
| `id` | 16 hex characters: the start of the SHA-256 over the type, repo, SHA, ref, target, note kind and text and the time in UTC, joined by NUL bytes, plus the branch for a checkout. The same hook run or note gives the same id, and readers keep the first copy. |
| `type` | `commit`, `merge`, `rewrite`, `push`, `note`, `note_updated` or `note_removed`; `checkout`, a branch switch, is written only by older versions, still read and left out of reports |
| `time` | RFC 3339 with the zone offset where it was recorded |
| `device` | the machine that recorded it; reserved, not written yet |
| `repo` | the repository's alias, or its folder name |
| `remote` | the origin URL without credentials |
| `branch`, `sha`, `ref`, `subject`, `author` | Git details: branch, commit SHA, ref name such as `refs/heads/main`, first line of the commit message, author email |
| `kind` | a note's kind: `work`, `meeting`, `blocker` or `next` |
| `text`, `time_from`, `time_to`, `project` | a note's text, its time range as `HH:MM`, and the repo or alias it belongs to |
| `target`, `target_time` | for `note_updated` and `note_removed`: the id and time of the note they change |

Empty fields are left out. A note is never rewritten: `note_updated` carries the note's new kind, text, time range
and project, `note_removed` deletes it, and both are filed on the note's day. Readers apply them in file order.

## Log repo layout

| Path | Written by | Holds |
|---|---|---|
| `events/YYYY/MM/DD.jsonl` | each push | the day's events, merged across machines by id (`merge=union`) |
| `events/YYYY/MM/DD.remote.jsonl` | n8n in remote mode | notes added through Telegram `/add`, in the event format; DevTrack never writes it |
| `events/YYYY/MM/DD.changes.json` | each push after a lookup | the day's change records |
| `events/YYYY/MM/DD.generated.md` | each report merge | the lines the day's last merge generated |
| `logs/…` | each report merge | the report files, named by `report.filename` |
| `.devtrack/` | each push | the report settings |
| `archive/<year>.zip` | the year-end archive | a finished year, named by `archive.name` |

### Change records

`events/YYYY/MM/DD.changes.json` holds the merge and pull requests a lookup found, as one JSON object replaced in
full (never appended to):

```json
{
  "v": 1,
  "day": "2026-12-01",
  "changes": [
    {
      "repo": "app",
      "remote": "git@gitlab.example.com:team/app.git",
      "branch": "feature/login",
      "number": 12,
      "title": "Add login form",
      "state": "merged",
      "url": "https://gitlab.example.com/team/app/-/merge_requests/12",
      "pipeline": "success",
      "project": "Shop App"
    }
  ]
}
```

`state` and `pipeline` are as the code host gives them; `pipeline` is empty when there is none. `project` is
the project's name on the code host (the GitLab project's name, the GitHub repository's name), left out when there is
none. A later lookup
replaces the records of the branches it looked up and keeps the rest.

### Generated lines

`events/YYYY/MM/DD.generated.md` is the day's section as the last merge wrote it, without the hand-written lines it
kept: Markdown, the heading line first. The next merge of the day drops the lines of its current section that are in
this file and no longer in the data, so a line you added or edited by hand is always kept.

### Report files

A report file is Markdown named by `report.filename`, a Go template over the fields `.ISOYear`, `.ISOWeek`,
`.Monday`, `.Friday`, `.Date`, `.Year` and `.Weekday` (see `[report]` in the [configuration guide](configuration.md)).
The defaults are `logs/{{.ISOYear}}/{{.ISOYear}}_W{{.ISOWeek}}_{{.Monday}}-{{.Friday}}.md` for `weekly-days` and
`logs/{{.ISOYear}}/{{.Date}}.md` for `daily`. Each day is one section that starts with `## <Weekday> - <Mon_DD>`,
such as `## Tuesday - Dec_01`; DevTrack finds a day by that heading and replaces only that section.

A format of your own is a folder with `file.md.tmpl`, rendered with the fields above plus `.Heading` and `.Weekdays`
(the day headings Monday to Friday), and `day.md.tmpl`, which must start with `## {{.Heading}}` and also gets `.Work`,
`.Meetings`, `.Tasks` (each with `.Title` and `.Lines`), `.Blockers`, `.Next`, `.HasItems` and the raw `.Day`.

### `.devtrack/`

Each push replaces `.devtrack/` with what another machine, such as n8n in remote mode, needs to write the same report:

| File | Holds |
|---|---|
| `prompt.md` | the LLM prompt in use |
| `report.toml` | `format`, `filename` and, when set, `language` |
| `<format>/file.md.tmpl`, `<format>/day.md.tmpl` | the format's two templates |

```toml
format = 'weekly-days'
filename = 'logs/{{.ISOYear}}/{{.ISOYear}}_W{{.ISOWeek}}_{{.Monday}}-{{.Friday}}.md'
language = 'English'
```

DevTrack on your machine reads its own config, not `.devtrack/`.

### Year-end archive

`archive/<year>.zip` holds the year's files at their paths in the log repo: `logs/<year>/…` by ISO year and
`events/<year>/…` by calendar year, remote notes, change records and generated lines included, as `archive.include`
lists them. Each entry matches the SHA-256 of its original before the originals are removed. Once the zip is in the
log repo, devtrack writes nothing more for that year: the sync leaves its days out, and notes and daily runs for its
days are refused.

## Remote mode webhook

After each push in remote mode, `devtrack daily` POSTs the day to `pipeline.remote.webhook` as JSON:

```json
{
  "v": 1,
  "day": "2026-03-02",
  "events": 5,
  "repos": [{"name": "api", "branches": ["main", "feature/login"]}],
  "lookup": {"changes": 2, "notes": ["gitlab.example.com: lookup skipped by the user, not reachable: no route to host"]}
}
```

`day` is the run's day, `events` the day's event count, `repos` the day's repos with their branches, and `lookup` the
number of requests found and why hosts were skipped. The events themselves are in the log repo. Any status but 2xx is
an error.

### Decision endpoint

While a code host behind a VPN is unreachable, DevTrack polls the webhook's sibling path `decision` once a minute:
`GET https://n8n.example.com/webhook/devtrack/decision?date=2026-03-02`. The reply is `{"decision": "skip"}`,
`{"decision": "keep"}` or `{"decision": ""}`; only `skip` ends the wait.

### Signature

With a secret set, each request carries `X-DevTrack-Signature: sha256=<hex>`: the HMAC-SHA256 of the raw body keyed
with the secret, as GitHub signs its webhooks. A decision poll has no body and signs the raw query string, such as
`date=2026-03-02`. The receiver computes the same value and compares the two in constant time.

## Report webhook output

An `[[outputs]]` section with `type = "webhook"` POSTs the day's report as JSON, signed as above when it has a
secret:

```json
{"day": "2026-12-01", "path": "logs/2026/2026_W49_Nov_30-Dec_04.md", "section": "## Tuesday - Dec_01\n\n- Review backlog\n", "content": "# Weekly Activity Log …"}
```

`day` is `YYYY-MM-DD`, `path` the report file in the log repo, `section` the day's section and `content` the whole
file.

## Commands and flags

The commands and flags in `devtrack --help` and each command's `--help` are stable, with their short forms and value
types. `devtrack hook` is internal; see below.

## Git hook shims

`devtrack install` writes a shim for every hook Git knows into its own hooks folder, and points Git at that folder
with `includeIf "gitdir:<root>/"` sections between `# devtrack:begin` and `# devtrack:end` in your global Git config.
Each shim runs the hook Git would have run without DevTrack, with the same arguments and standard input, and keeps its
exit code. The shims of `post-commit`, `post-merge`, `post-rewrite` and `pre-push` then call
`devtrack hook <name> <args…>` with the same arguments (and standard input for `post-rewrite` and `pre-push`) and
discard its output; `pre-push` calls it only when the hook before it passed. `devtrack hook` never fails the Git
command: errors go to `hook.log` in the state folder.

<!-- {% endraw %} -->
