# Remote mode

By default DevTrack runs the whole daily pipeline on your machine (`local` mode). In `remote` mode your machine only
collects and pushes, and a self-hosted [n8n](https://n8n.io) instance writes the report and sends it. Use it when the
machine you work on should not call an LLM or hold the output credentials, or when the report should go out even if
the machine is off at report time.

## What runs where

| Step | Local mode | Remote mode |
|---|---|---|
| Record Git events and manual entries | your machine | your machine |
| Look up merge and pull requests | your machine | your machine |
| Push events and change records to the log repo | your machine | your machine |
| Merge the day into the report with an LLM | your machine | n8n |
| Commit the report, send it to Telegram and Drive | your machine | n8n |
| Telegram bot (`/add`, `/today`, `/week`, `/status`) | `devtrack bot` | n8n |
| VPN question | Telegram output | n8n, through Telegram |

The report is the same in both modes. Each push publishes the report settings to `.devtrack/` in the log repo (the
format's templates, the prompt, and `report.toml` with the format, file name, language and Drive format), and n8n
reads them from there. The few places where n8n's report can differ are listed in the n8n README.

## Set up

1. Import and configure the workflows as described in
   [`deploy/n8n/README.md`](https://github.com/flockyn/devtrack/blob/main/deploy/n8n/README.md): a self-hosted n8n
   with `git`, a clone of your log repo with push access, the variables and the credentials. n8n does not need the
   `devtrack` binary, so the n8n setup stays as it is when you update devtrack.
2. Pick a shared secret and give it to both sides: `DEVTRACK_WEBHOOK_SECRET` in n8n, and the same value in your
   config, here through an environment variable:

   ```toml
   [pipeline]
   mode = "remote"

   [pipeline.remote]
   webhook = "https://n8n.example.com/webhook/devtrack/daily"
   secret  = "env:DEVTRACK_WEBHOOK_SECRET"
   ```

3. Remove `[llm]` and `[[outputs]]` from your config, or leave them: in remote mode no output runs on your machine and
   `devtrack install` does not start the bot. Keep `[[hosts]]`: the lookup still runs on your machine, where the
   VPN is.
4. Run `devtrack install` again, then `devtrack daily` once to check the whole chain.

## How a run goes

1. `devtrack daily` collects the day's events, looks up their merge and pull requests, and pushes the events,
   the change records and `.devtrack/` to the log repo.
2. It POSTs the day to the webhook, signed with the secret:

   ```json
   {
     "v": 1,
     "day": "2026-03-02",
     "events": 5,
     "repos": [{"name": "api", "branches": ["main", "feature/login"]}],
     "lookup": {"changes": 2, "notes": []}
   }
   ```

   The events themselves are not in the body; n8n reads them from the log repo. With `trigger = "push"` it skips
   this POST, and the log repo's push webhook starts step 3 instead.
3. n8n pulls the log repo, merges the day into the report file, commits it as `docs: <day>`, and sends the section to
   Telegram and a copy to Google Drive.

Work done after a day's run lands on that day's report at the next run: before its own day, the run pushes and POSTs
each day of the last 7 whose events changed after its report, one push and one call per day, so n8n makes that day's
report again (see [Configuration](configuration.md#schedule)). A day whose call failed is tried again at the next run.
With `trigger = "push"` the run's push already starts those days, and nothing else is caught up.

If no webhook came for a day, n8n's fallback schedule runs the summary itself at 20:00 on weekdays from what is in the
log repo.

## The Drive copy

n8n makes the Drive copy in the format `drive` in `[pipeline.remote]` sets (see
[Configuration](configuration.md#pipelineremote)), `docx` by default: its Markdown node turns the report file into
HTML, Google Drive converts that to a Google Doc, and the Doc is exported to the format and uploaded to the folder,
then removed. `gdoc` keeps the Google Doc, and `md` uploads the report file as it is. The format is pushed with the
report settings, so changing it needs no change in n8n. Since Google's converter makes the copy, its layout can differ
from the `.docx` local mode uploads.

Changing the format in the middle of a week leaves the week's copy in the old format in Drive, and `/week` links the
copy in the new format only after the next daily run. The Drive folder must be in My Drive; shared drives are not
supported.

## Hosts behind a VPN

The lookup runs on your machine, so it still waits for a host with `requires_vpn` until `schedule.wait_deadline`. The
question is asked by n8n on Telegram: while it waits, `devtrack daily` polls the decision endpoint next to the
webhook (`https://n8n.example.com/webhook/devtrack/decision?date=2026-03-02`) once a minute, and stops waiting when
you press **Skip**.

## Signatures

Every request carries `X-DevTrack-Signature: sha256=<hex>`, the HMAC-SHA256 of the raw body keyed with the secret;
a decision poll, which has no body, is signed over its query string (`date=2026-03-02`). n8n rejects requests
without a valid signature, and every request while its secret is empty.
