#!/usr/bin/env python3
"""Checks for the Overseer's own tools, with no KnockBot running.

    python3 overseer/selftest.py
"""
import json
import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import overseer_core as core  # noqa: E402

FAILS = []


def check(name, ok, detail=""):
    print(("  PASS  " if ok else "  FAIL  ") + name)
    if not ok:
        FAILS.append(name + ((": " + detail) if detail else ""))


def main():
    with tempfile.TemporaryDirectory() as tmp:
        kb = os.path.join(tmp, "knockbot")
        other = os.path.join(tmp, "wpsentry")
        for d in (kb, other):
            os.makedirs(d)
        open(os.path.join(kb, "runner.go"), "w").write("func work() { recorded_on := 1 }\n")
        open(os.path.join(other, "core.py"), "w").write("def record():\n    return {'recorded_on': []}\n")

        state = os.path.join(tmp, "state")
        os.makedirs(state)
        readable = os.path.join(tmp, "my-wordpress")
        os.makedirs(readable)
        open(os.path.join(readable, "routes_updates.py"), "w").write(
            "def recorded_on():\n    return []\n")
        json.dump({"repos": [
            {"name": "wpsentry", "path": other},
            # No .git of its own, so `knockbot repo add` took it only with
            # --search-only. It still has to be searchable: that flag is about
            # whether a job can be opened here, not about whether it can be read.
            {"name": "my-wordpress", "path": readable, "search_only": True},
        ]}, open(os.path.join(state, "repos.json"), "w"))

        core.REPO = kb
        core.HOME = tmp

        # 1. The default is still the KnockBot clone, so nothing that worked changes.
        r = core.source("recorded_on")
        check("the default search is still the harness's own clone",
              r.get("hits") == 1 and "runner.go" in (r.get("lines") or [""])[0], json.dumps(r)[:120])

        # 2. A registered codebase can be searched by name.
        #
        # 4.4 and 4.15: the Overseer could not name the file behind `recorded_on: []`
        # because the code was in WP Sentry, outside the one clone it could read. It
        # reported that honestly and carried on, and the row stayed unactionable.
        r = core.source("recorded_on", repo="wpsentry")
        check("a registered codebase can be searched by name",
              r.get("hits") == 1 and "core.py" in (r.get("lines") or [""])[0], json.dumps(r)[:160])

        # 3. A name nobody registered says so, and says what it could have searched.
        #    Silence here reads as "no such code", which is the failure this is about.
        r = core.source("anything", repo="nope")
        check("an unregistered name is an error, not an empty result",
              r.get("error") and r.get("hits") is None, json.dumps(r)[:120])
        check("and it lists what can be searched",
              "wpsentry" in json.dumps(r), json.dumps(r)[:160])

        # 4. Still cannot read outside whichever repo was chosen.
        r = core.source("x", path="../../etc", repo="wpsentry")
        check("a path cannot escape the chosen repo", bool(r.get("error")), json.dumps(r)[:120])

        # 5. The list of what is searchable is readable on its own.
        names = [c["name"] for c in core.searchable()]
        check("searchable() names the harness and every registered repo",
              "knockbot" in names and "wpsentry" in names, str(names))

        # 6. A search-only codebase is readable. Pins the Go side's flag against this
        #    side: `search_only` decides whether a job can be opened, never whether
        #    the source can be read, and searchable() must keep ignoring it.
        names = [c["name"] for c in core.searchable()]
        check("a search-only codebase is still searchable", "my-wordpress" in names,
              str(names))
        r = core.source("recorded_on", repo="my-wordpress")
        check("and searching it by name finds the file",
              r.get("hits") == 1 and "routes_updates.py" in (r.get("lines") or [""])[0],
              json.dumps(r)[:160])

        # 7. No match and could-not-run stay different answers. An agent dropped two
        #    real candidates when "I could not run this" read as "there are no matches".
        r = core.source("thiswillnevermatchanything")
        check("no match is hits 0, not an error", r.get("hits") == 0 and not r.get("error"),
              json.dumps(r)[:120])

    print()
    if FAILS:
        print("%d failure(s):" % len(FAILS))
        for f in FAILS:
            print("  " + f)
        return 1
    print("ALL PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())
