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

- Source code, diffs, file names and file contents.
- Commit message bodies: only the subject line.
- Credentials: user names and passwords are stripped from remote URLs, and tokens stay in your config file.
- Anything in repositories outside your roots. The hooks are added only for the roots, through `includeIf` sections
  in your global Git config; other repositories are not touched.

The hooks make no network calls. Each one runs the repository's own hook first and keeps its result, then records
the event with at most four local Git calls.

## Where it goes

| Destination | What it gets | When |
|---|---|---|
| Your machine | the events, in the data directory, readable only by you | as you work |
| Your log repository | the events (`events/YYYY/MM/DD.jsonl`), the merge and pull requests found, the report settings in `.devtrack/`, and the reports | on each daily run |
| Your code hosts | which branches of which projects to look up, with your token; with `mine = true`, a request for the requests you worked on that day | on each daily run, only for remotes on that host, or always with `mine = true` |
| Your LLM provider | the prompt, the day's section as it is, and the day's data: entries, commit subjects, request titles and links, repository and branch names | on each daily run with an `[llm]` section |
| Your outputs | the report section or file | after each daily run |
| Your n8n | everything in the log repository, which it reads | in remote mode |
| GitHub | a request for the latest release | only when you run `devtrack update` |

The log repository holds the full event history, so keep it private. Host it wherever you like: any Git server works.

To keep the report off third-party servers entirely, use [Ollama](plugins.md#ollama) for the LLM, leave out
`[[outputs]]`, and host the log repository yourself. Without an `[llm]` section no LLM is called at all, and the
report is the plain list of the day's data.

DevTrack has no telemetry and no account. It talks only to the services in your config, and to GitHub when you
update it.

## Redaction

Some commit subjects or branch names carry things that should not leave your machine, such as customer or ticket
identifiers. Redaction masks them before the event is stored, so they never reach the log repository, the LLM or an
output:

```toml
[collect.redaction]
enabled  = true
patterns = ['(?i)customer-\d+', 'ACME-[A-Z]+-\d+']
```

Matches become `[REDACTED]` in commit subjects, branch and ref names, and the text of manual entries. Redaction does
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
