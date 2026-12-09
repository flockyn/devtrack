# Manual entries and the Today view

Git sees commits, merges and pushes. It does not see meetings, testing support, waiting for someone, or what you plan
next. Add those as manual entries; they go into the same day's section of the report.

## Kinds

| Kind | Prefix | Lands in the report |
|---|---|---|
| `work` | none | under **✅ Done**, with its project and its time range, else the time it was added |
| `meeting` | `@` | under **✅ Done**, marked `meeting`, with its project and its time range, else the time it was added |
| `blocker` | `!` | under **🚧 Blockers**, with its time range if it has one |
| `next` | `>` | under **➡️ Next**, with its time range if it has one |

## One line per entry

Every way of adding an entry reads the same one-line syntax: an optional prefix for the kind, the text, then in any
order a time range `HH:MM-HH:MM` (start before end) and a project `#name`.

```text
Support QA with the release 09:00-12:00
@ Sprint planning 10:00-11:00 #shop
! Waiting for database access from the infrastructure team
> Finish the refund flow #shop
```

A work entry or meeting without a time range shows one time, `HH:MM` in your time zone: when it was added, or with
`--date` the same time of day on the given date. Meetings are listed in time order, so a meeting without a range sorts
by when it was added. A blocker or next item without a range shows no time.

Editing an entry keeps its time. An entry with a range is stored at its range's start, so if an edit removes the range,
the entry shows that old start rather than when it was added.

The project is a repository's name or alias, as in the day's Git events. A `#` followed by digits only, such as
`#123`, is an issue reference and stays in the text.

## From the terminal

```bash
devtrack add "Support QA with the release" --time 09:00-12:00
devtrack add "@ Sprint planning 10:00-11:00 #shop"
devtrack add "Waiting for VPN access" --kind blocker --date 2026-12-01
devtrack add            # open the entry form
devtrack add --editor   # write several entries in $VISUAL or $EDITOR, one per line
printf '%s\n' "@ Standup 09:30-09:45" "> Review the API change" | devtrack add
```

`--kind`, `--time`, `--project` and `--date` apply to every entry and win over what the text says. Without `--date`
the entry is for today. A day of a year already archived in the log repo takes no new, edited or removed entries.

To see and remove entries:

```bash
devtrack list                     # today's manual entries and Git events, with their ids
devtrack list --date 2026-12-01
devtrack rm 3f9c                  # an id, or its first characters (at least 4)
```

Entries are never rewritten in place: an edit or a removal is recorded as a correction after the entry, so the local
store stays append-only and every machine ends up with the same result.

## From Telegram

With a Telegram output in local mode, `devtrack install` runs `devtrack bot`, which takes `/add` with the same text:

```text
/add @ Sprint planning 10:00-11:00
```

In remote mode n8n's bot answers `/add` instead. There, `/add` picked from the command menu, with no text, makes the
bot ask for the note: reply to its question with the text. See [Plugins](plugins.md#telegram) and
[Remote mode](remote-mode.md).

## The Today view

`devtrack` with no arguments opens the Today view in the terminal: the day's manual entries and Git events, in time
order.

| Key | Action |
|---|---|
| `←` `→` | previous or next day |
| `↑` `↓` | select an entry |
| `a` | add an entry in a form: kind, text, time range, project and date (`tab` completes the kind and the day's projects) |
| `i` | add one line, in the syntax above |
| `e` | edit the selected manual entry in the form |
| `d` | delete the selected manual entry, once confirmed |
| `p` | preview the day's section without the LLM and the merge request lookup, so it works offline |
| `r` | run `devtrack daily` for the day and show its log |
| `s` | show the status |
| `c` | open Settings, to see and change the config file; see [Configuration](configuration.md#settings) |
| `esc` | close a panel |
| `?` | list the keys |
| `q` | quit |

An entry added without a time range takes the time it is saved, not the time the view opened, even past midnight. On
a day you moved to, it takes that day at the time of saving. The form that `devtrack add` opens without text times its
entry the same way, with `--date` too.

`devtrack --no-tui` prints the help instead, as does `devtrack` when its output is not a terminal. `NO_COLOR` turns
the colors off.

## Seeing the result

```bash
devtrack status            # today's events and the next scheduled run
devtrack report preview    # the day's section as the next run would write it
```

Entries added to a past day are pushed with the next run, and that day's section is written again when you run
`devtrack daily --date <day>`.
