#!/usr/bin/env python3
"""The Overseer's tools — watching KnockBot from inside it.

Read-only, every one of them. Proposing a change is writing a file; making one is
a separate capability that does not exist yet, on purpose: the first version of
this watches and argues, and nothing it concludes reaches the code without
somebody saying so.
"""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))

from mcp.server.fastmcp import FastMCP

import overseer_core as core

mcp = FastMCP("overseer")


def _json(o):
    return json.dumps(o, indent=2, default=str)


@mcp.tool()
def new_conversation(agent: str = "") -> str:
    """Everything said to any agent since you last looked.

    This is your starting point on a scheduled run. It advances a marker, so a
    line is given to you once — call it, judge what came back, and act on it.
    `new: 0` means nothing has happened and there is nothing to report: say
    nothing at all rather than writing that you found nothing.
    """
    return _json(core.since_last_look(agent or None))


@mcp.tool()
def read_conversation(agent: str = "", limit: int = 60) -> str:
    """The recent conversation, whether or not you have seen it.

    For going back over something — what was asked before a job started, what an
    agent promised. `new_conversation` is for finding out what is new.
    """
    return _json({"lines": core.conversation(agent or None, limit)})


@mcp.tool()
def list_jobs(agent: str = "", only_open: bool = False, limit: int = 25) -> str:
    """Recent jobs: who ran them, what state they ended in, and their one-line note.

    A note is a summary and often the only thing anybody saw. When a job matters,
    read its transcript rather than trusting the note.
    """
    return _json({"jobs": core.jobs(agent or None, limit, only_open)})


@mcp.tool()
def read_job(job_id: str) -> str:
    """One job in full, with the files left in its working copy."""
    return _json(core.job(job_id))


@mcp.tool()
def read_transcript(job_id: str, grep: str = "", limit: int = 40) -> str:
    """What a job actually did — every tool it called, and what it said.

    The most useful thing you have. A job's note says what it concluded; the
    transcript shows what it tried, which is where a fault in the harness is
    visible: a tool that was not there, a call that was refused, a question asked
    that had already been answered, work done and never shown.
    """
    return _json(core.transcript(job_id, grep or None, limit))


@mcp.tool()
def search_source(pattern: str, path: str = "", limit: int = 40, repo: str = "") -> str:
    """Search a codebase for a pattern.

    Use it to check a theory before writing it down. "The agent could not do X"
    is a complaint; "it could not do X because `Ask` drops the servers at
    talk.go:141" is a finding somebody can act on. Never propose a change to code
    you have not read.

    `repo` picks which codebase; leaving it empty searches the harness, which is
    what this always did. Call `codebases` to see what else is there — the fault
    you are looking at is often in the app an agent was talking to rather than in
    KnockBot, and a search of the wrong source returns nothing and reads exactly
    like "this code does not exist".

    A name nothing knows is an error that lists the real ones, and a source that
    is not on this machine says so. Neither is ever an empty result.
    """
    return _json(core.source(pattern, path or None, limit, repo or None))


@mcp.tool()
def codebases() -> str:
    """Which codebases you can search, and where each one is.

    Read this before concluding that code does not exist. You can only report on
    what you can read, and that is a narrower claim than "I searched and found
    nothing" — one you have made before, about `recorded_on`, when the code was in
    WP Sentry and you were searching KnockBot.
    """
    return _json({"codebases": core.searchable()})


@mcp.tool()
def repo() -> str:
    """The state of the source clone: branch, head, whether it is dirty, recent
    commits. Read this before proposing anything, so you are not proposing what
    was fixed an hour ago.
    """
    return _json(core.repo_state())


@mcp.tool()
def service_health() -> str:
    """Is the harness running, which version, and what it has recently failed to
    do. Lines marked `!!!` are the harness saying it could not do something — the
    cheapest place to find a fault nobody reported.
    """
    return _json(core.service())


if __name__ == "__main__":
    mcp.run()
