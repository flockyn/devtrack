# n8n workflows for remote mode

In remote mode (`[pipeline] mode = "remote"`) the workstation collects the day's events, looks up its merge and pull
requests, and pushes the events, the requests it found (`events/YYYY/MM/DD.changes.json`), the commit changes it
recorded, if `[diffs]` is on (`events/YYYY/MM/DD.diffs.jsonl`), and `.devtrack/` to the log repository. It then calls a webhook, or the log repo's host calls one on the push (`[pipeline.remote] trigger =
"push"`), and these n8n workflows make the report there: the same section local mode makes, committed to the same file, then sent to Telegram
and Google Drive. n8n also owns the Telegram bot in remote mode: `/add`, `/today`, `/week`, `/status` and the VPN
question.

| File | Workflow | What it does |
|---|---|---|
| `daily.json` | DevTrack daily summary | Webhook `POST /webhook/devtrack/daily`, also run by the GitHub push workflow as a sub-workflow. Checks the signature, pulls the log repo, reads `.devtrack/`, the day's events, its merge and pull requests and its commit changes, asks the LLM to merge the day into its section, with the commit changes as context, checks the answer (one retry, then the plain-list fallback; an answer quoting a changed line or a path of the commit changes is rejected too), writes and commits the report as `docs: <day>` with the lines it generated (`events/YYYY/MM/DD.generated.md`, which the day's next run replaces), makes the Drive copy of the report file in the format `drive` in `report.toml` sets (see [The Drive copy](#the-drive-copy)), creates or updates it in a Drive folder, and sends the section to Telegram as a card: the day and its number of Done items, each Done item with its project, status, links, time and sentence, the blockers and next steps, and the Drive link. A day without events, or with only the checkout events older versions recorded, sends "No activity"; a failure sends its error. |
| `fallback.json` | DevTrack fallback schedule | At 20:00 on weekdays, posts a signed fallback run for today to the daily webhook. The daily workflow runs it only when no webhook came for that day. |
| `github.json` | DevTrack GitHub push | Webhook `POST /webhook/devtrack/github`, the log repo's push webhook. Checks GitHub's `X-Hub-Signature-256` with `DEVTRACK_GITHUB_SECRET` (401 without a valid one), answers a `ping` with 200, and on a push to the default branch takes the day each of the push's `chore: events through <day>` commits names, an empty one included, and the days whose `events/YYYY/MM/DD.jsonl` those commits added or changed, each day once; a named day that isn't a real date is left out. With `trigger = "push"` devtrack makes such a commit on every daily run, an empty one when nothing changed, so every run starts its day's report. It runs the daily summary for each, oldest first, as a sub-workflow (Execute Workflow) with a signed request, and waits for each day's run to end before it starts the next, so the days run one at a time and in order, and each sends its own Telegram card. A day whose run fails does not stop the next. The workflows' own commits (`docs: <day>`, remote notes) start nothing. A day run this way counts as the day's webhook for the fallback. |
| `decision.json` | DevTrack VPN decision | Webhook `GET /webhook/devtrack/decision?date=YYYY-MM-DD`, which `devtrack daily` polls while a code host behind a VPN is unreachable. The first poll of a day sends the question to Telegram with **Keep waiting** and **Skip** buttons; every poll gets `{"decision": "skip"}`, `"keep"` or `""`. `POST` on the same path records a button press. |
| `telegram.json` | DevTrack Telegram | The bot's Telegram trigger. Answers only the configured chat: `/add <text>` writes a note to `events/YYYY/MM/DD.remote.jsonl`; a bare `/add`, as the command menu sends it, asks "What should I add to today's log?" with the reply box open, and the reply is written as the note; `/today` runs the daily summary again, `/week` sends this week's report file as a card: the week, its number of Done items, each day's items with their status, link and time, then its blockers, and the link of the week's Drive copy, in the format the daily workflow made it; `/status` sends a dashboard card: today's events by kind, read as the report reads them (edited and removed notes applied, checkouts left out), the log repo's last commit, when today's report was committed (`docs: <today>`) and the fallback run's time; and a button press on the VPN question goes to the decision workflow. |

## What n8n needs

- A self-hosted n8n (the workflows use Execute Command and read and write the log repo, which n8n Cloud does not allow).
- `git` in the n8n container (or host). The workflows need nothing else from devtrack: the Drive copy is made with
  n8n's Markdown node and Google Drive.
- A clone of the log repository at `DEVTRACK_LOG_REPO`, with a commit identity (`git config user.name`,
  `user.email`) and push access, such as a deploy key with write access. The workflows pull, commit and push there.
- These n8n settings:

  ```sh
  NODE_FUNCTION_ALLOW_BUILTIN=crypto,fs,path   # Code nodes check signatures and read the log repo
  N8N_BLOCK_ENV_ACCESS_IN_NODE=false           # the Config nodes read the DEVTRACK_* variables
  NODES_EXCLUDE="[]"                           # n8n 2 disables Execute Command by default
  ```

  With task runners, set `NODE_FUNCTION_ALLOW_BUILTIN` for the runner too. Instead of allowing environment access you
  may type the values into the Config node of each workflow.

### Variables

Each workflow starts with a Config node that reads these environment variables:

| Variable | Used by | Value |
|---|---|---|
| `DEVTRACK_WEBHOOK_SECRET` | all | The shared secret; the same value as `secret` in the workstation's `[pipeline.remote]`. Requests without a valid signature get 401, and so does every request while it is empty. |
| `DEVTRACK_GITHUB_SECRET` | github | The log repo webhook's secret on GitHub. Deliveries without a valid `X-Hub-Signature-256` get 401, and so does every delivery while it is empty. |
| `DEVTRACK_LOG_REPO` | daily, telegram | Path of the log repo clone (default `/data/worklog`). |
| `DEVTRACK_TIMEZONE` | all | The workstation's time zone, such as `Asia/Jakarta`, for "today" and the day of `/add` notes; falls back to `GENERIC_TIMEZONE`, then UTC. |
| `DEVTRACK_TELEGRAM_CHAT_ID` | daily, decision, telegram | The chat the bot sends to and answers. |
| `DEVTRACK_DAILY_URL` | fallback, telegram | The daily webhook's production URL, such as `https://n8n.example.com/webhook/devtrack/daily`. The decision URL is its sibling. |
| `DEVTRACK_LLM_URL` | daily | An OpenAI-compatible chat completions endpoint, such as `https://llm.example.com/v1/chat/completions`. |
| `DEVTRACK_LLM_MODEL` | daily | The model name to ask. |
| `DEVTRACK_DRIVE_FOLDER_ID` | daily, telegram | The Drive folder that holds the report copies. |

Set the n8n instance's time zone (`GENERIC_TIMEZONE`) to the workstation's too: the fallback schedule runs at 20:00 in
it. Change its cron expression (`0 20 * * 1-5`) to match `schedule.days`.

### Credentials

Create these in n8n, then pick them in the nodes that use them after the import:

| Credential type | Used by | Notes |
|---|---|---|
| `telegramApi` | daily, decision, telegram | The bot's token. Telegram gives updates to one reader only: do not run `devtrack bot` with the same token. |
| `httpHeaderAuth` | daily (Ask LLM, Ask again) | Header `Authorization`, value `Bearer <api key>`; any value for a local model that needs none. |
| `googleDriveOAuth2Api` | daily (Find in Drive, Upload as Google Doc, Export, Update in Drive, Upload to Drive, Remove Google Doc, Trash Google Doc), telegram (Find week in Drive) | A Google OAuth client with Drive access; the same credential in all. In **Find in Drive** and **Upload as Google Doc**, HTTP Request nodes, pick it under **Predefined Credential Type**. |

## Import

1. In n8n, **Workflows > Import from File**, once per file, or from the command line:
   `n8n import:workflow --input=deploy/n8n/daily.json` (and the same for the other four).
2. Open each workflow, pick the credentials in the nodes that show a warning, and save. In the GitHub push workflow's
   **Run the daily summary** node, pick the **DevTrack daily summary** workflow: n8n gives it its id on import.
3. Activate all five. The webhook URLs are then:
   - `https://n8n.example.com/webhook/devtrack/daily` (`POST`, from `devtrack daily`)
   - `https://n8n.example.com/webhook/devtrack/decision` (`GET` polls from `devtrack daily`, `POST` from the Telegram workflow)
   - `https://n8n.example.com/webhook/devtrack/github` (`POST` from the log repo's host, with `trigger = "push"`)
4. On the workstation, point remote mode at them and set the same secret:

   ```toml
   [pipeline]
   mode = "remote"

   [pipeline.remote]
   webhook = "https://n8n.example.com/webhook/devtrack/daily"
   secret  = "env:DEVTRACK_WEBHOOK_SECRET"
   ```

### Start the report from the log repo's push

With `trigger = "push"` in the workstation's `[pipeline.remote]`, `devtrack daily` only pushes, and the log repo's
host starts the report. That leaves the workstation one network dependency, the log repo, and a later push that
carries work done after a day's run makes that day's report again. On GitHub, in the log repo's **Settings >
Webhooks > Add webhook**:

- **Payload URL**: `https://n8n.example.com/webhook/devtrack/github`
- **Content type**: `application/json`
- **Secret**: the value of `DEVTRACK_GITHUB_SECRET`
- **Which events**: **Just the push event**

GitHub sends a `ping` when the webhook is saved; a green check on it in **Recent Deliveries** shows that n8n took it.
Another host works if it sends GitHub's push payload and `X-Hub-Signature-256` header.

GitHub lists at most 20 commits in a push's payload, so a push of more `chore: events through` commits, such as a
backlog of runs whose pushes failed, may leave out days changed only in the later ones, without a notice. `/today`
makes today's report again; an earlier day's is made again by the next push that changes its events. devtrack commits
only when the events changed, so this is rare. The workflow sends no Telegram note for it, since it holds no Telegram
credential.

## The Drive copy

The daily workflow reads the format of the Drive copy from `drive` in `.devtrack/report.toml`, which devtrack pushes
from `[pipeline.remote] drive` in the workstation's config; a `report.toml` without it, pushed by an older devtrack,
means `docx`. Changing the format needs no change in n8n. The copy has the report file's name with the
format's extension, and is created in `DEVTRACK_DRIVE_FOLDER_ID` or updated there when it exists.

| `drive` | Copy | How it is made |
|---|---|---|
| `docx`, `pdf`, `odt`, `rtf`, `html`, `txt` | `<name>.<format>` | The Markdown node turns the report file into HTML, **Upload as Google Doc** uploads it converted to a Google Doc (`<name>.<format> (converting)`), **Export** downloads that Doc in the format, the file is uploaded, and the Doc is deleted, or moved to the trash when it cannot be deleted. |
| `gdoc` | `<name>`, a Google Doc | The HTML is uploaded converted to a Google Doc, or into the week's Doc when it exists. |
| `md` | `<name>.md` | The report file is uploaded as it is. |

Google Drive's own upload does not convert, so **Upload as Google Doc** is an HTTP Request node that calls the Drive
API's multipart upload with the Drive credential. **Find in Drive** is one too: it lists the week's copy in the folder,
and an empty list means the copy is uploaded new. A Drive failure still sends the Telegram card, with "Drive copy
failed at" the step that failed and its error in place of the link. The first failed step ends the Drive copy: the
steps after it do not run, so the card names the cause, such as a Drive credential to reconnect. A format this
workflow does not know, from a newer devtrack, is such a failure too, and its error says to update the n8n workflows.
The temporary Google Doc is removed after the copy is uploaded, or after a later step failed; when it can be neither
deleted nor trashed, the card says it was left in the folder, to delete by hand.

Changing the format in the middle of a week leaves the week's copy in the old format in the folder, next to the new
one, and `/week` links the copy in the new format only once the next daily run has made it. Only folders in My Drive
are supported, not shared drives: **Upload to Drive** uploads to My Drive.

## The log repo lock

Every run that writes to the clone takes a lock first, so two runs at once (a push, `/today`, the fallback,
`/add`) wait their turn instead of failing on Git's `index.lock` or writing over each other's report. The
lock is the directory `.git/devtrack.lock` in the clone at `DEVTRACK_LOG_REPO`, made with `mkdir`, which is atomic. Its
`owner` file names the run that holds it, as the workflow, its execution id and the day, with the time it took the
lock (UTC); `since` holds that time in Unix seconds, `execution` the execution id.

- **Held** by the daily run from the pull to the push of the report, and by `/add` around writing, committing and
  pushing the note.
- **Waiting.** A run that finds the lock taken tries again every 10 seconds, for up to 25 minutes. That is longer than
  the stale limit, so a lock left by a crash is taken over rather than waited out. A run that still has no lock stops,
  writes nothing, and sends the usual failure message (`/add` replies "Failed: ...") naming the run that holds the lock
  and since when.
- **Release.** The push releases the lock, and so do the failure and "No activity" messages, also when a step after
  the lock fails, and `/add`'s "Failed: ..." reply when its note is refused or can't be written. A run releases only
  its own lock.
- **Stale.** A lock older than 20 minutes is stale: the next run removes it, takes the lock and says so in its
  Telegram message, also when the run fails or the note is refused after that. A lock without a usable `since` is
  aged by its directory's time. Only one run takes a stale lock over: it does so while it holds a second lock,
  `.git/devtrack.lock.takeover`, and only if the lock is still the one it found stale. That second lock is held for a
  moment; one older than 60 seconds is left by a crash and removed.

The limits are the `lockEvery`, `lockWait` and `lockStale` values (seconds) in the Config nodes of the daily and
Telegram workflows. To clear a lock by hand, check that no run is still going in n8n's **Executions** list, then
remove the directory, with the default clone path:

```sh
rm -rf /data/worklog/.git/devtrack.lock /data/worklog/.git/devtrack.lock.takeover
```

## Signatures

Every request carries `X-DevTrack-Signature: sha256=<hex>`, the HMAC-SHA256 of the raw body keyed with the shared
secret, as `devtrack daily` sends it. A decision poll has no body, so it is signed over the raw query string,
`date=YYYY-MM-DD`. The fallback schedule and the Telegram workflow sign their own requests to the daily and decision
webhooks the same way, with `"v": 1` and the day in the body; the daily workflow also reads `"fallback": true` and
`"rerun": true` there. The GitHub push workflow signs the day it hands the daily workflow as a sub-workflow the same
way, and the daily workflow checks it as it checks a webhook call.

## Where the report differs from local mode

The daily workflow reads `.devtrack/` (`report.toml`, `prompt.md`, the format's templates), so it uses the same format,
file name, language and prompt as the workstation. It mirrors the report package's reading of events and change records,
plain section with request links and statuses, prompt, answer checks, fallback and section replacement in its Code
nodes; tests compare it with local mode on the same
fixture days. Where n8n cannot do the same:

- **Requests from an earlier run of the day.** `DD.changes.json` keeps a branch's records when a later run skipped or
  could not reach its host, or skipped the lookup, so n8n still lists those requests where local mode, on that run,
  lists the branch as "in progress". A day pushed by a devtrack without change records has none either.
- **Change records of another format version** stop the run with an error.
- **Built-in templates only.** n8n cannot run Go templates. The weekly-days and daily formats are rendered in code;
  a changed template in `.devtrack/`, another format, or a filename pattern with more than `{{.Field}}` values stops
  the run with an error. The built-in day template of earlier versions is rendered as the current one, and the
  built-in prompt published with it is replaced by the current one.
- **Headings** are found with a line parser that knows ATX and setext headings, fenced code and lists, not
  goldmark; a day heading inside an HTML block or a block quote may be taken for a real one.
- **The LLM** is any OpenAI-compatible chat completions endpoint, called with up to three tries. The answer checks and
  the one retry with the problems are the same; the wording of an LLM error differs.
- **Telegram** gets the section as a card, split between lines into messages of up to 4096 characters; the `/week`
  card is split between days, or between lines of a day too long alone. A single line longer than that is not
  split. Markdown links, `**bold**` and `` `code` `` are kept; other Markdown is sent as written. A day in the earlier
  layout, without the Done, Blockers and Next labels, is sent as bullets. The `/week` card leaves out days without
  entries. `/today` runs the summary again instead of replying with a preview, and
  `/status` sends a dashboard card where local mode sends plain text. The VPN question names the day, not the
  host, and is sent on the first poll.
- **The Drive copy** is made by Google's converter, from HTML that n8n's Markdown node makes of the report file, so
  its layout can differ from the `.docx` local mode's `gdrive` output uploads.
- **One writer at a time.** The daily and Telegram workflows share one clone, so they take turns through a lock
  (see [The log repo lock](#the-log-repo-lock)). devtrack's local mode needs none: it runs once per day on the
  workstation.

## Tests

`go test ./test/deploy/n8n` parses the exports, checks the webhook paths against what `devtrack daily` calls, and runs
each Code node's JavaScript with Node.js (skipped when `node` is not installed): the signature checks against
`internal/webhook`, `/add` against `devtrack add`'s events, and the daily report against local mode's merge with the
same fake LLM answers. It also runs the lock's commands with `sh` and Git: runs that wait their turn, time out, fail or
find a stale lock, and the push workflow's loop over its days. n8n itself is not started: there is no end-to-end run of
the workflows, so the node wiring, credentials and the Telegram, Drive and LLM calls are checked by structure only. The
Drive copy's Code nodes run for each format: the name, the Drive query, the export MIME type and the upload request.
