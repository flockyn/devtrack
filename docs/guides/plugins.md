# Plugins
<!-- {% raw %} -->

Every integration in DevTrack is a plugin chosen in the config file: code hosts, LLMs, outputs and report formats.
This guide says what each built-in one does; [Configuration](configuration.md) lists their keys.

| Kind | Section | Built in |
|---|---|---|
| Code hosts | `[[hosts]]` | `gitlab`, `github` |
| LLMs | `[llm]` | `anthropic`, `openai`, `ollama` |
| Outputs | `[[outputs]]` | `gitrepo` (always on), `telegram`, `gdrive`, `webhook`, `file` |
| Report formats | `[report]` | `weekly-days`, `daily`, or your own templates |

## Code hosts

Each day `devtrack daily` takes the distinct remote and branch pairs from the day's events and asks the code hosts
for their merge and pull requests. A host is asked only about branches pushed to a remote on it; a host that owns
none of the day's branches is not contacted. The requests found go into the report as links with their state
(merged, open, closed) and pipeline or check status, and into the log repo as the day's change records
(`events/YYYY/MM/DD.changes.json`). A branch without a request is listed as in progress.

Requests time out after 30 seconds. A rate-limited request is retried once when the host asks to wait a minute or
less.

### GitLab

Works with gitlab.com and self-hosted GitLab through the REST API v4. Give the base URL and a personal access token
with the `read_api` scope. The project is the path of the remote, nested groups included, over SSH or HTTPS.

### GitHub

Works with github.com and GitHub Enterprise Server through the REST API. Leave `url` out for github.com; for
Enterprise Server give its base URL (the API is under `/api/v3`). The token needs read access to the repositories'
pull requests, commit statuses and checks. A pull request's check status combines the commit statuses and check runs
of its head commit: failure if any failed, else pending if any is unfinished, else success.

### Hosts behind a VPN

Set `requires_vpn = true` on a host that is only reachable over a VPN. Before the lookup DevTrack tries to connect to
it; while it is unreachable it checks again every minute until `schedule.wait_deadline`, then goes on without it.
With a Telegram output you get a message with **Keep waiting** and **Skip** buttons; no answer means keep waiting.
A skipped host is noted in the run's log, and its branches are listed without requests.

To skip every lookup for one run, use `devtrack daily --skip-lookup`.

## LLMs

The LLM merges the day into its section of the report file. It gets the prompt as system prompt, and the current
section (which may hold lines you wrote by hand) and the day's data, rendered as a plain section in the report's
format, as user prompt.

DevTrack checks the answer before using it: it must start with the day's heading, keep every hand-written line, keep
every link from the data, and add no link that is in neither. A hand-written line indented under a bullet must stay
under that bullet when the answer has it; when the bullet is gone from the data, the line becomes a top-level bullet.
A rejected answer is asked for once more with the problems listed. When it is rejected again, the LLM fails or there
is no `[llm]` section at all, the section is the fallback: the plain list with your hand-written lines under their
bullets, after the line they followed, and your other hand-written lines first. Each call times out after two minutes
and asks for at most 4096 tokens.

A day is merged again on each run, so running `daily` twice in a day updates the section instead of adding to it.

### Anthropic

Anthropic's Messages API. Needs `api_key`; the model defaults to `claude-sonnet-5-5`.

### OpenAI and compatible APIs

OpenAI's Chat Completions API, and any server with the same API, such as OpenRouter, Groq, vLLM or LM Studio: set
`base_url` to the URL that `/chat/completions` lives under. `api_key` is sent as a Bearer token when set. The model
defaults to `gpt-4o-mini`.

### Ollama

A model served by Ollama, by default at `http://localhost:11434` with `llama3.2`. No key is sent and nothing leaves
your machine.

## Outputs

Outputs get the report after it is written. A day without events makes no report, and outputs send nothing for it. The checkout events older versions
recorded don't count.

### gitrepo

Always on, set up by `[log_repo]`. Commits the report file together with the day's events as `docs: <day>`, and
pushes. It runs first, so the report is committed before any other output sends it.

### telegram

Sends the day's section to a chat as plain text, split into several messages when it is longer than Telegram allows.
It also tells you when a run fails or partly fails, asks the VPN question (see above), and sends a one-line summary of
each year-end archive.

To set it up, create a bot with [@BotFather](https://t.me/BotFather), send it a message, and put its token and your
chat's id in the config. In local mode `devtrack install` also runs `devtrack bot` as a service, which answers your
chat:

| Command | Answer |
|---|---|
| `/today` | Today's section as it would be written now (`devtrack report preview`). |
| `/week` | The current report file. |
| `/status` | What was recorded and when the next run is (`devtrack status`). |
| `/add <text>` | Adds a manual entry, with the same text as `devtrack add`, such as `/add @ Sprint planning 10:00-11:00`. |

The bot answers only the configured chat. Telegram gives a bot's updates to one reader only, so run one bot per token.

### gdrive

Keeps one file per report period in a Google Drive folder, as `.docx` (converted by DevTrack itself) or `.md`, and
updates it on every run. The first upload creates the file; later runs update it in place, even after you move or
rename it. With `archive.send_to_outputs`, each year's archive zip goes into an `archive` folder next to the report
folders: with `folder = "Activity/{{.ISOYear}}"`, into `Activity/archive`.

DevTrack uses your own Google OAuth client:

1. In the Google Cloud console, enable the Google Drive API and create an OAuth client of type **Desktop app**.
2. Put its id and secret in the `gdrive` output.
3. Run `devtrack auth gdrive`. It opens Google's sign-in page and keeps the refresh token in the state directory,
   readable only by you.

DevTrack asks only for the `drive.file` scope: it can see the files it made and nothing else in your Drive.

### webhook

POSTs the report as JSON:

```json
{
  "day": "2026-12-01",
  "path": "logs/2026/2026_W49_Nov_30-Dec_04.md",
  "section": "## Tuesday - Dec_01\n...",
  "content": "# Weekly Activity Log - W49 ...\n..."
}
```

`section` is the day's section and `content` the whole file. With a `secret`, the request carries
`X-DevTrack-Signature: sha256=<hex>`, the HMAC-SHA256 of the raw body keyed with the secret, as GitHub signs its
webhooks. Any status other than 2xx is an error. Each post times out after 30 seconds.

### file

Copies the report file under its own name into a local folder, such as one a sync client (Dropbox, OneDrive,
Syncthing) keeps in step with other machines. An older copy is replaced atomically.

## Report formats

| Format | File | Sections |
|---|---|---|
| `weekly-days` | one per ISO week, such as `logs/2026/2026_W49_Nov_30-Dec_04.md` | one per day, `## Tuesday - Dec_01` |
| `daily` | one per day, such as `logs/2026/2026-12-01.md` | the day's |

Only the day's section is replaced on each run; anything else in the file, including notes you add under other
headings, is kept byte for byte. Within the section, lines you wrote by hand are kept too.

For your own format, copy the [built-in templates](https://github.com/flockyn/devtrack/tree/main/internal/report/templates)
into a folder, change them, and set `report.format` to that folder and `report.filename` to a pattern. See
[Configuration](configuration.md#report).

`devtrack convert docx <report.md>` writes a Word copy of any report file, next to it unless `-o` names another path.

## Writing a plugin

Plugins are Go packages compiled into the binary. Each registers itself under its kind and name with the keys its
config section accepts; the config file then selects it by `type` (or `provider` for `[llm]`). The
[`internal/plugin`](https://github.com/flockyn/devtrack/tree/main/internal/plugin) package describes the registry and
the interfaces, and the built-in plugins under it are the examples. Proposals for new plugins are welcome on the
[issue tracker](https://github.com/flockyn/devtrack/issues).
<!-- {% endraw %} -->
