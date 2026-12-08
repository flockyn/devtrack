# Privacy

DevTrack collects locally, shares only metadata, and leaves the log with you. This page says exactly what it records,
where each piece goes, and what it never touches.

## What is recorded

The Git hooks record four operations: commits, merges, rewrites (amend and rebase) and pushes. For
each one DevTrack stores:

| Field | Example |
|---|---|
| type and time, with its time zone offset | `commit`, `2026-12-01T10:42:07+01:00` |
| repository name: its alias, or else its folder name | `shop` |
| remote URL, with any user name and password removed | `git@example.com:team/shop.git` |
| branch, and for pushes the ref pushed to | `feature/login`, `refs/heads/feature/login` |
| commit SHA | `3f9c1e2…` |
| commit subject: the first line of the message only | `Add login form` |
| author email | `you@example.com` |

Manual entries store their kind, text, time range and project. Removing or editing an entry adds a correction after
it rather than rewriting it.

Events are recorded only when both are true:

- the repository is under one of `collect.roots` and matches none of `collect.exclude`;
- the author is one of your `identities`: the commit's author for a commit, and for the other operations the author
  Git would record now, that is your own `user.email`. Commits by others are not recorded.

## What is never recorded

- Source code, diffs, file names and file contents, unless you turn on [commit changes](#commit-changes).
- Commit message bodies: only the subject line, unless you turn on commit changes.
- Credentials: user names and passwords are stripped from remote URLs, and tokens stay in your config file.
- Anything in repositories outside your roots. The hooks are added only for the roots, through `includeIf` sections
  in your global Git config; other repositories are not touched.

The hooks make no network calls. Each one runs the repository's own hook first and keeps its result, then records
the event with at most four local Git calls, and one more for commit changes when they are on.

## Where it goes

| Destination | What it gets | When |
|---|---|---|
| Your machine | the events, in the data directory, readable only by you | as you work |
| Your log repository | the events (`events/YYYY/MM/DD.jsonl`), the merge and pull requests found, the commit changes if they are on (`events/YYYY/MM/DD.diffs.jsonl`), the report settings in `.devtrack/`, and the reports | on each daily run |
| Your code hosts | which branches of which projects to look up, with your token; with `mine = true`, a request for the requests you worked on that day | on each daily run, only for remotes on that host, or always with `mine = true` |
| Your LLM provider | the prompt, the day's section as it is, and the day's data: entries, commit subjects, request titles and links, repository and branch names, and the commit changes if they are on | on each daily run with an `[llm]` section, or from n8n in remote mode |
| Your outputs | the report section or file, and with `archive.send_to_outputs` the year-end archive zip, which holds the year's event files, commit changes included (Google Drive uploads it; Telegram gets a one-line summary) | after each daily run; the archive once a year |
| Your n8n | everything in the log repository, which it reads | in remote mode |
| GitHub | a request for the latest release | only when you run `devtrack update` |

The log repository holds the full event history, so keep it private. Host it wherever you like: any Git server works.

To keep the report off third-party servers entirely, use [Ollama](plugins.md#ollama) for the LLM, leave out
`[[outputs]]`, and host the log repository yourself. Without an `[llm]` section no LLM is called at all, and the
report is the plain list of the day's data.

DevTrack has no telemetry and no account. It talks only to the services in your config, and to GitHub when you
update it.

## Commit changes

A commit subject says little: `fix: handle nil token in refresh` cannot become "users whose session ran out are now
signed out cleanly" without knowing what changed. With `[diffs]` the commit hook records more, filtered on your
machine before anything leaves it. It is off by default, and you choose it per repository: `diffs.mode` for all of
them, and `[[diffs.override]]` by folder or by code host (see the [configuration guide](configuration.md#diffs)).

| Mode | What is recorded |
|---|---|
| `off` | nothing beyond the events above |
| `stats` | the commit message body, and each changed file's path with its added and removed line counts |
| `lines` | `stats`, plus the changed lines themselves, without context lines, after the filters below |

Where it goes: the push copies the records to your log repository (`events/YYYY/MM/DD.diffs.jsonl`), and the report
gives them to your LLM provider as context for describing the work: from your machine in local mode, from n8n in
remote mode. The prompt tells the model to explain what changed without quoting code, file paths or identifiers, and
an answer that holds a changed line of 20 characters or more, or a file path from the records, is rejected. The plain
list, without an LLM, never uses them. Merges and rebases record nothing; an amend records the new commit.

The year-end archive zips the year's `events/` folder, commit changes included, and with `archive.send_to_outputs`
(on by default) hands the zip to the outputs that take it: Google Drive uploads it. To keep the records off your
outputs, turn `send_to_outputs` off, or take `events` out of `archive.include`.

Records are filtered once, when the commit is recorded. Changing `diffs.mode`, `diffs.exclude`, `diffs.strict` or
your redaction patterns later changes only the commits that follow: records already captured stay as they are, and
are still pushed. To take a day's records back, delete `events/YYYY/MM/DD.diffs.jsonl` in the data directory first,
so the next push doesn't send it again, then delete it in the log repository and push. The log repository's Git
history still holds it until you rewrite that history.

What the filters catch, before a record is stored:

- **Sensitive and noisy files** keep only their path and counts, marked `skipped` with the reason: `.env*`, `*.env`,
  `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.jks`, `*.tfvars`, `*.tfvars.json`, SSH keys (`id_rsa*`, `id_ed25519*`,
  `id_ecdsa*`, `id_dsa*`), `.npmrc`, `.netrc`, `.pypirc`, and any file or folder named `*secret*` or `*credential*`
  (`secret file`); `config/**`, `deploy/**`, `k8s/**` (`config`); lock files; `vendor/**` and `node_modules/**`;
  generated files, with "generated" or "do not edit" in their first lines; binaries; and your own `diffs.exclude`
  patterns.
- **Documentation** (`*.md`, `*.rst`, `*.adoc`, `*.txt`, `README*`, `CHANGELOG*`, `docs/**`) keeps only its path and
  counts, so a docs-only commit still shows as work.
- **Comments**: in files of a known language, comment-only lines are left out and only counted, and a trailing
  comment is cut from its code line. Comments are where names, tickets and opinions tend to be. Block comments and
  docstrings are followed through the file in your working tree; when it no longer matches the commit, a changed line
  that may be inside one is left out and counted too.
- **Secrets** in each kept line, path and the body are replaced with `«redacted»`: API keys and tokens of the common
  providers, JWTs, private key blocks, passwords and secrets assigned in code, YAML, env, properties and INI files,
  quoted or not, credentials in URLs and connection strings, `curl -u` and Basic or Bearer authorization, email
  addresses, phone numbers, IP addresses, and host names where a host is expected (in a URL, after a user, or as a
  host or server setting), except the public example ones such as `example.com`. With `diffs.strict = true` a file
  with any match keeps no lines at all and is marked `skipped: "secret"`.
- **Your redaction patterns** run over the body, the paths and the lines too.
- **Size**: a commit with more than `diffs.max_lines` changed lines is recorded as `stats`.

What they cannot catch: ordinary code that is confidential because of what it does. A pricing rule, a fraud check or
an unreleased feature looks like any other code, and no filter can tell. Neither can they tell a secret in a format
they don't know, or a customer's name in a string. Turn `lines` on only where sending code to your log repository and
your LLM provider is allowed; for work repositories, `stats` is the recommended setting unless it is. Run
`devtrack diffs` to see a day's records exactly as the push sends them, which setting chose each mode, and for commits
without a record whether diffs were off for the repo or the capture failed.

## Redaction

Some commit subjects or branch names carry things that should not leave your machine, such as customer or ticket
identifiers. Redaction masks them before the event is stored, so they never reach the log repository, the LLM or an
output:

```toml
[collect.redaction]
enabled  = true
patterns = ['(?i)customer-\d+', 'ACME-[A-Z]+-\d+']
```

Matches become `[REDACTED]` in commit subjects, branch and ref names, the text of manual entries, and the bodies,
paths and lines of [commit changes](#commit-changes). Redaction does
not change repository names, remote URLs or author emails (use `collect.aliases` for names, and `collect.exclude` to
leave a repository out), and it does not apply to merge and pull request titles, which come from the code host at
report time.

Redaction applies to events recorded after it is turned on. Events already stored keep their text.

## Secrets

Tokens and API keys live in your config file, which DevTrack refuses to read when other users can (`chmod 600` on
Linux and macOS). Any secret can instead be an `env:NAME` reference to an environment variable. Secrets are never
copied to the log repository, and `devtrack config show` masks them. The Google sign-in token from
`devtrack auth gdrive` is kept in the state directory, readable only by you, and DevTrack asks Google only for the
files it makes (the `drive.file` scope).

With `ssl_verify = false` on a code host, its certificate is not checked and the token is sent to whoever answers.
Use it only for a server you trust on a network you trust.

## Removing it

```bash
devtrack uninstall                    # remove the hooks, the includeIf sections, the schedule and the bot
devtrack uninstall --keep-data=false  # also delete the recorded events on this machine
```

Your repositories' own hooks are left as they were. The log repository and the config file are yours to keep or
delete.
