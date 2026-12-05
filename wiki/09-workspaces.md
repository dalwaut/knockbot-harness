# Workspaces

> **Status: built.** The folders and the version control work. Nothing forces an
> agent to use them yet — that comes with the agent runner.

## One folder tree per business

```
~/.local/share/knockbot/workspaces/
  Boxwood/
    shared/            files the bots on this business hand each other
    agents/ledger/     one bot's own scratch space
    jobs/t0001/        one job's working copy
  vela/
    ...
```

Set `KNOCKBOT_HOME` to put it somewhere else.

## A bot can't reach another business's files

A path that climbs out of its own business is **refused** — including a sneaky
one through a shortcut/symlink, and including anything absolute.

It's refused, not quietly corrected. A silently "fixed" path is a wrong answer
with no evidence.

## Every job is version-controlled from the first second

When a job is created, KnockBot makes it a folder with version control turned on
and commits the brief before the bot does anything.

| You can | Which means |
|---|---|
| See exactly what changed | The approval screen shows a real diff, not a description |
| Throw away today's work | One command, back to the last good point |
| Undo a step that was already saved | Roll back to any earlier point |

> **This covers files, and only files.** It cannot unsend an email or un-spend
> money. Only the approval gate stands in front of those.

## What each bot can log into

A bot can use a login only if **all three** are true:

1. The connection is switched on in the [shared list](15-capabilities.md)
2. That bot has been granted it
3. It belongs to that bot's business (or to all)

Anything else simply isn't there for it.

```bash
knockbot cap credentials ledger
knockbot cap credentials ledger --check   # does it resolve? never shows it
```

KnockBot stores **where** a login lives — never the login itself. It's fetched
the moment it's needed and never written down.
