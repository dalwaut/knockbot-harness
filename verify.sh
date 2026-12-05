#!/usr/bin/env bash
# Prove KnockBot works, from nothing but this repo.
#
#   ./verify.sh              everything that does not need a running service
#   ./verify.sh --live       also test the running service, and the public door
#
# Written for someone - or something - handed this repo with no context.
set -uo pipefail

# The Go toolchain and the build cache, found the same way by every script here.
. "$(dirname "${BASH_SOURCE[0]}")/toolchain.sh"

cd "$(dirname "${BASH_SOURCE[0]}")"
fails=0
pass() { printf '  \033[32mPASS\033[0m  %s\n' "$*"; }
fail() { printf '  \033[31mFAIL\033[0m  %s\n' "$*"; fails=$((fails+1)); }
# Not called "head": a function by that name shadows the real head, and every
# "| head -1" in this script quietly printed a section title instead.
section() { printf '\n\033[1m%s\033[0m\n' "$*"; }

# The binary serves internal/server/assets (go:embed); web/ is where the viewer
# is edited. They are two copies of the same files and nothing copies one to the
# other, so an edit to web/ alone builds a binary that still serves the old UI -
# a fix that is live everywhere except in the app. Cheapest possible guard.
section "The embedded viewer matches web/"
drift=""
# The list is web/ itself, not a copy of it written out here. A new script had
# to be remembered in two places in this file, in index.html twice and in two
# test pages - and the one that gets forgotten is the one nothing tells you
# about, because a page that never loads a file simply does without it.
for f in $(cd web && ls -1 *.js *.css *.html *.webmanifest); do
    cmp -s "web/$f" "internal/server/assets/$f" || drift="$drift $f"
done
# And the other direction, which nothing checked until a 136 KB test page was
# committed into the embedded assets and served live at /patch.html. The loop
# above walks web/ and asks whether assets has each file; it can never see a
# file assets has and web/ does not, so the one kind of drift it cannot detect
# is the kind that adds something. One name for two different checks - see
# ~/Vault/Todo for the pattern - and only one of them existed.
extra=""
for f in $(cd internal/server/assets && ls -1); do
    [ -f "web/$f" ] || extra="$extra $f"
done
if [ -n "$extra" ]; then
    drift="$drift$extra (in internal/server/assets with no counterpart in web/)"
fi
if [ -z "$drift" ]; then
    pass "internal/server/assets is level with web/, both directions"
else
    fail "web/ and internal/server/assets differ:$drift - copy them over before building"
fi

# Run once, and report from what it actually said.
#
# This ran `go test ./...` three times and still printed nothing about which test
# failed. `set -o pipefail` is on, so a failing `go test`'s status becomes the
# whole pipeline's - which makes `if go test ... | grep -q ...` false EXACTLY when
# the tests fail, and the block that prints the detail is skipped precisely when
# it is the only thing anybody wants.
#
# It cost an afternoon. An agent working on this codebase was handed 401
# characters saying FAIL and nothing else, and answered - correctly - that it
# could not act on that. A suite that says only "red" is a suite that cannot be
# handed to anybody, person or agent.
section "Every script finds the same toolchain"
# The guard for the fault that produced this section.
#
# Discovery lived in verify.sh alone, so `./verify.sh` went green, exported its
# PATH into a subshell that exited, and ship.sh's `go build` failed two lines
# later on the toolchain verify.sh had just found. Fixing verify.sh and not
# ship.sh is the whole shape of the bug, and nothing would have said so - both
# files looked right on their own.
#
# So: any script here that runs go must source toolchain.sh, and none may test
# for go with `command -v`, which a version manager's shim satisfies with nothing
# behind it. Add a script that builds and forget the line, and this says so.
# The needle is built from two pieces so this check does not match itself, and
# comments are stripped first so a line explaining the trap is not read as the
# trap. Both of those were false positives on the first run of this check.
NEEDLE="command -v"
drift=""
for f in verify.sh deploy/ship.sh install.sh; do
    code="$(grep -v '^[[:space:]]*#' "$f")"
    if printf '%s' "$code" | grep -qE '\bgo (build|test|vet|install|run)\b' \
       && ! printf '%s' "$code" | grep -q 'toolchain\.sh'; then
        drift="$drift $f(does not source toolchain.sh)"
    fi
    if printf '%s' "$code" | grep -q "$NEEDLE go"; then
        drift="$drift $f(tests for go the way a shim satisfies)"
    fi
done
if [ -z "$drift" ]; then
    pass "verify.sh, deploy/ship.sh and install.sh all source toolchain.sh"
else
    fail "a script needs go but does not find it the shared way:$drift"
fi

section "Go tests"
TESTS="$(go test ./... 2>&1)"
if [ $? = 0 ]; then
    pass "go test ./..."
else
    fail "go test ./... said:"
    printf '%s\n' "$TESTS" | grep -vE '^(ok|\?)[[:space:]]' | head -40 | sed 's/^/          /'
fi

section "Vet"
VET="$(go vet ./... 2>&1)"
if [ $? = 0 ]; then
    pass "go vet ./..."
else
    fail "go vet ./... said:"
    printf '%s\n' "$VET" | head -20 | sed 's/^/          /'
fi

section "Build"
if go build -o /tmp/knockbot-verify ./cmd/knockbot 2>/dev/null; then
    pass "binary builds"
else
    fail "binary builds"
fi

section "The Overseer server parses"
# overseer/ is python, so nothing in the Go build or vet ever looks at it. It
# lived outside any git repository until it was moved in here, which means a
# typo in it was found only when the watching agent's next scheduled run failed
# to start. This is the cheapest guard that says so at check time instead.
if python3 -m py_compile overseer/mcp_server.py overseer/overseer_core.py 2>/tmp/kb-pyc-err; then
    pass "overseer/mcp_server.py and overseer/overseer_core.py compile"
else
    fail "overseer/ does not compile:"
    sed 's/^/          /' /tmp/kb-pyc-err
fi
rm -rf overseer/__pycache__ /tmp/kb-pyc-err

section "The Overseer's own checks"
# It compiles above; this runs it. The Overseer is the thing that reports on
# everything else, so a fault in it is a fault nobody else will catch: its search
# returning nothing when it could not run is how two real candidates were dropped,
# and searching the wrong codebase reads exactly the same way from outside.
if OUT=$(python3 overseer/selftest.py 2>&1); then
    pass "$(printf '%s' "$OUT" | grep -c PASS) checks: search scope, unknown names, path containment"
else
    fail "overseer/selftest.py:"
    printf '%s\n' "$OUT" | sed 's/^/          /' | tail -12
fi
rm -rf overseer/__pycache__

section "Every agent is built in one place"
# docs/00-STANDARDS.md section 3. Four paths create an agent: the setup wizard,
# the viewer (which the MCP connector's agent-new dispatches to), `knockbot cap
# new`, and the Telegram admin flow. Each used to write its own store.Agent
# literal and three of the four wrote Grants: []string{}, so the starter set
# existed and was handed out by nobody.
#
# The rule is structural rather than remembered: newAgent is the only place an
# agent is built, so a fifth path cannot avoid the starter set. Checked by looking
# for the literal rather than for the call, because the call can be lines away
# from the append and a proximity test called the setup wizard a violation on the
# first run of this check.
LITERALS=$(grep -ln 'store\.Agent{' cmd/knockbot/*.go 2>/dev/null \
    | grep -v '_test\.go$' | grep -v '^cmd/knockbot/agentnew\.go$' || true)
if [ -z "$LITERALS" ]; then
    SITES=$(grep -c 'a\.newAgent(' cmd/knockbot/*.go 2>/dev/null \
        | grep -v '_test\.go' | awk -F: '{n+=$2} END {print n+0}')
    pass "$SITES agent-creation sites, all through newAgent"
else
    fail "an agent is built outside newAgent, so it will miss the starter set:"
    printf '          %s\n' $LITERALS
    printf '          %s\n' "newAgent in cmd/knockbot/agentnew.go is the only place an agent is built."
    printf '          %s\n' "See docs/00-STANDARDS.md section 3."
fi

section "The starter set is listed where people read it"
# The list lives in BuiltIns() and in docs/00-STANDARDS.md on purpose: one is what
# the code does, the other is what somebody adding a bot reads. Two places that
# must agree will stop agreeing, so this is the thing that says when they have.
MISSING=""
for id in $(grep -B3 'Default: true' internal/registry/registry.go \
        | grep -o 'ID: "[a-z-]*"' | sed 's/ID: "//;s/"//'); do
    grep -q "\`$id\`" docs/00-STANDARDS.md || MISSING="$MISSING $id"
done
if [ -z "$MISSING" ]; then
    pass "every default built-in appears in docs/00-STANDARDS.md"
else
    fail "default built-in(s) not in the standards appendix:$MISSING"
fi

section "A ship moves the source the clone follows"
# deploy/ship.sh used to push the current branch's own ref to the mirror. The far side
# fast-forwards the server clone's `main` from its upstream, so shipping from a branch
# moved the binary and left the source alone: a new binary over a stale clone, and a
# codebase job still cut from the old base. Two sessions hit it on the same day, one
# without noticing until the next ship happened to come from main.
#
# It also made the mirror accumulate a branch per ship, which is a deploy record that
# gets harder to read rather than easier.
if grep -q 'HEAD:main' deploy/ship.sh; then
    pass "ship.sh pushes what it ships as main, whatever branch it was built from"
else
    fail "ship.sh no longer pushes HEAD:main to the mirror."
    printf '          %s\n' "Shipping from a branch will move the binary and leave the clone's main behind,"
    printf '          %s\n' "so a codebase job is cut from stale source. See the comment in deploy/ship.sh."
fi
if grep -q 'BRANCH_REF' deploy/ship.sh; then
    fail "ship.sh is pushing a branch ref again: that is the fault above."
fi
# And the other half of the same mechanism. docs/00-STANDARDS.md section 10, "A codebase
# job is cut from what shipped, on purpose": the base is knowable only because the far
# side fast-forwards the clone from the mirror. Drop that line and the clone's main stays
# wherever it was, the binary moves without it, and nobody can say what a job started
# from. The push above is necessary and not sufficient.
if grep -qF 'merge --quiet --ff-only @{u}' deploy/ship.sh; then
    pass "the far side fast-forwards the clone from the mirror, so a job's base is what shipped"
else
    fail "ship.sh no longer fast-forwards the server clone from its upstream."
    printf '          %s\n' "A codebase job would be cut from whatever that clone happens to hold, which is"
    printf '          %s\n' "no longer the commit that is running. See section 10 of docs/00-STANDARDS.md."
fi

section "What can be read and what can be worked in are two lists"
# docs/00-STANDARDS.md section 10a. One registry answers both questions, because a second
# list of searchable paths is a second thing to keep in step. But a codebase can be
# readable without being branchable - my-wordpress is 87 files tracked by a parent repo
# and has no .git of its own - so the answers are not the same list.
#
# Offering a search-only codebase as somewhere to work is how an agent is told it may do
# something that is then refused, which reads to it as the harness being broken.
if grep -q 'a.repos.Workable()' cmd/knockbot/viewersay.go; then
    pass "a conversation offers only the codebases a job can actually be opened in"
else
    fail "viewersay.go is listing codebases with All() again, not Workable()."
    printf '          %s\n' "A search-only codebase will be offered as somewhere to work and then refused"
    printf '          %s\n' "when the offer is pressed. See section 10a of docs/00-STANDARDS.md."
fi
# And the refusal itself stays in one place. Two hand-written refusals are two chances to
# say something different about the same state.
refusals=$(grep -rl 'WhyNotWorkable()' cmd/knockbot/*.go internal/repo/*.go 2>/dev/null | grep -vc '_test.go$')
if [ "$refusals" -ge 3 ]; then
    pass "both job paths ask the same method why a codebase cannot be worked in"
else
    fail "a job path is no longer checking WhyNotWorkable() (found in $refusals files, want 3)."
    printf '          %s\n' "A job created in the app and a job an agent offers must both refuse a"
    printf '          %s\n' "search-only codebase, with the same sentence. internal/repo/repo.go owns it."
fi

section "Every wiki link goes somewhere"
# docs/00-STANDARDS.md section 9. Deleting a stale page left two other pages
# linking to it, and a wiki link that 404s is worse than the stale page was: the
# stale page at least said something. Found by grepping for it afterwards, which
# only works if somebody remembers to grep.
#
# wiki/ only. docs/ is a record of how things came to be and is allowed to name a
# file that no longer exists, which is the whole difference between the two.
DEAD=""
for f in wiki/*.md; do
    for target in $(grep -o ']([0-9A-Za-z._-]*\.md)' "$f" 2>/dev/null | sed 's/](//;s/)//'); do
        [ -f "wiki/$target" ] || DEAD="$DEAD $f->$target"
    done
done
if [ -z "$DEAD" ]; then
    PAGES=$(ls wiki/*.md | wc -l | tr -d ' ')
    pass "$PAGES wiki pages, every link between them resolves"
else
    fail "wiki link(s) pointing at nothing:"
    printf '          %s\n' $DEAD
fi

section "One parser for a question's choices"
# docs/00-STANDARDS.md section 2. There were two, in two languages, and they did
# not match: Go's accepted "1)" and "1.", the viewer's accepted "1)" with a single
# digit only. So a bot numbering its choices "1." got buttons on a phone and a wall
# of prose in the app, while the Go file's comment said both surfaces read the
# question the same way. They did, once.
#
# The split happens server side now, in lineAsk, and both surfaces read the list it
# produces. This is a guard on the two names the old copy was built from rather
# than an attempt to recognise any regex: it catches the copy coming back the way
# it was written, and it is honest that a new one under a new name would get past
# it. The behaviour itself is covered by the browser fixture and by
# TestAProseNumberedLineArrivesAlreadySplit.
# One needle, the name the old copy had, because it is the only one that does not
# cry wolf. Two others were tried and both failed on a clean tree: `matchAll`,
# which app.js uses for links, and a regex built to recognise regexes, which
# matched the syntax highlighter's number patterns. A check with a false positive
# on a clean tree is a check somebody turns off, and then it guards nothing.
#
# So this catches the copy coming back the way it was written, and does not pretend
# to catch one written fresh under another name. What catches that is the pair of
# tests above: the browser fixture renders a line that arrives already split, and
# TestAProseNumberedLineArrivesAlreadySplit proves the server is what splits it.
BACK=$(grep -l -- 'parseOptions' web/*.js 2>/dev/null || true)
if [ -z "$BACK" ]; then
    pass "the viewer has no parser of its own; lineAsk splits once, server side"
else
    fail "the viewer has its own choice parser again, in:"
    printf '          %s\n' $BACK
    printf '          %s\n' "The server sends options already split, and strips the prose it split."
    printf '          %s\n' "See docs/00-STANDARDS.md section 2 and lineAsk in cmd/knockbot/tell.go."
fi

section "The full protocol suite, against a throwaway server"
HOME_DIR="$(mktemp -d)"
# A fresh install has no agents, and the suite assigns a job to one.
KNOCKBOT_HOME="$HOME_DIR" /tmp/knockbot-verify agent add inbox "Email triage and drafting" \
    --project selftest --operates "Draft replies. Never send." >/dev/null
KNOCKBOT_HOME="$HOME_DIR" KNOCKBOT_APPROVE_SECRET=verify \
    /tmp/knockbot-verify serve --port 8791 >"$HOME_DIR/out" 2>&1 &
SRV=$!
sleep 1
if KNOCKBOT_APPROVE_SECRET=verify python3 spike/selftest.py http://127.0.0.1:8791 2>&1 | tail -1 | grep -q "ALL PASS"; then
    pass "28 checks: OAuth discovery, DCR, PKCE, refresh, handshake, both tools"
else
    fail "protocol suite - rerun by hand: python3 spike/selftest.py http://127.0.0.1:8791"
fi
kill $SRV 2>/dev/null
rm -rf "$HOME_DIR"

section "The viewer, in a real browser"
# web/tests/patch.html drives the real app.js and friends against made-up state
# and writes one line per check. Every check must read true.
# Any Chromium will do, and which one is on the box is not something this suite
# gets to have an opinion about. It hunted for the binary called "chromium" and
# failed on a machine that had Google Chrome and nothing else - reporting a
# broken viewer when what was missing was a name.
BROWSER=""
for b in chromium chromium-browser google-chrome google-chrome-stable chrome; do
    if command -v "$b" >/dev/null; then BROWSER="$b"; break; fi
done
if [ -n "$BROWSER" ]; then
    T="$(mktemp -d)"
    cp web/tests/patch.html "$T/index.html"
    cp web/*.js web/style.css "$T/"
    # Opened as a file, not served over HTTP.
    #
    # There used to be a python http.server on a port of its own here, and inside
    # the knockbot service Chrome answered every such request with
    # ERR_ACCESS_DENIED - a 185 KB error page instead of the suite - while curl
    # and python reached the very same port from the very same unit, and the same
    # suite passed over ssh. So a codebase job could never go green: t0066 and
    # t0067 both reported "browser checks did not run" about two failures that
    # were nothing to do with their diff, and both stopped to ask about it.
    # Reproduced down to one systemd property, ReadWritePaths=, which is not
    # something the service can give up.
    #
    # The page never needed a server. It is a static file whose scripts sit beside
    # it, so file:// runs all of it - which also retires the port, the race for it
    # and the one-second sleep. Verified under the service's own unit settings:
    # 121 checks, none failing.
    #
    # A profile of its own, because without it every run shares the default Chrome
    # profile and a lock left by a killed one stops the next at startup.
    #
    # And keep stderr. Discarding it turned every failure into a bare "no result",
    # which is the same uselessness as the go test line that started all of this.
    RESULT=$(timeout 90 "$BROWSER" --headless=new --no-sandbox --disable-gpu \
        --user-data-dir="$T/profile" --virtual-time-budget=10000 \
        --dump-dom "file://$T/index.html" 2>"$T/browser.err" \
        | grep -o 'id="result">[^<]*' | tail -1 | sed 's/id="result">//')
    BROWSER_ERR="$(grep -viE "^\[|DevTools listening|GPU|Fontconfig|dbus|libva" "$T/browser.err" \
        | grep -v '^$' | tail -4)"
    rm -rf "$T"
    total=$(printf '%s' "$RESULT" | tr '|' '\n' | grep -c ':')
    bad=$(printf '%s' "$RESULT" | tr '|' '\n' | grep ':' | grep -v ':true' || true)
    if [ -z "$RESULT" ] || printf '%s' "$RESULT" | grep -q '^ERROR\|^running'; then
        fail "browser checks did not run: ${RESULT:-the page returned nothing}"
        if [ -n "$BROWSER_ERR" ]; then
            printf '%s\n' "$BROWSER_ERR" | sed 's/^/          /'
        else
            printf '          %s said nothing on stderr either\n' "$BROWSER"
        fi
    elif [ -n "$bad" ]; then
        fail "browser checks - these did not pass:"
        printf '%s\n' "$bad" | sed 's/^/          /'
    else
        pass "$total browser checks via $BROWSER: patching, chat, gates, wizard, routines, workflows, capabilities"
    fi
else
    fail "no chromium found - the browser checks need one of: chromium, chromium-browser, google-chrome"
fi

if [ "${1:-}" = "--live" ]; then
    section "The installed service"
    if systemctl --user is-active --quiet knockbot; then pass "service running"; else fail "service not running - ./install.sh"; fi
    if curl -fsS http://127.0.0.1:"${KNOCKBOT_PORT:-8787}"/healthz >/dev/null; then
        pass "healthz answers"
    else
        fail "healthz - see: journalctl --user -u knockbot -n 40"
    fi

    section "The viewer is not reachable from outside"
    code=$(curl -s -o /dev/null -w '%{http_code}' -H "Tailscale-Funnel-Request: ?1" http://127.0.0.1:"${KNOCKBOT_PORT:-8787}"/api/state)
    if [ "$code" = "404" ]; then pass "viewer answers 404 through the tunnel"; else fail "viewer answered $code through the tunnel - it must be 404"; fi
    code=$(curl -s -o /dev/null -w '%{http_code}' -H "X-Forwarded-For: 100.64.0.1" -H "Tailscale-User-Login: someone@example" http://127.0.0.1:"${KNOCKBOT_PORT:-8787}"/api/state)
    if [ "$code" = "404" ]; then pass "viewer answers 404 to the rest of the tailnet"; else fail "viewer answered $code to a tailnet request - it must be 404"; fi

    # The portal, if it is on: this machine's own login gets in, and only
    # through the tailnet - never through the public door.
    if command -v knockbot >/dev/null && knockbot portal status 2>/dev/null | grep -q "portal OPEN"; then
        me=$(knockbot portal who 2>/dev/null | head -1 | sed 's/^allowed: //' | cut -d, -f1 | tr -d ' ')
        code=$(curl -s -o /dev/null -w '%{http_code}' -H "X-Forwarded-For: 100.64.0.1" -H "Tailscale-User-Login: $me" http://127.0.0.1:"${KNOCKBOT_PORT:-8787}"/api/state)
        if [ "$code" = "200" ]; then pass "portal on: $me gets the viewer over the tailnet"; else fail "portal is on but $me got $code"; fi
        code=$(curl -s -o /dev/null -w '%{http_code}' -H "Tailscale-Funnel-Request: ?1" -H "Tailscale-User-Login: $me" http://127.0.0.1:"${KNOCKBOT_PORT:-8787}"/api/state)
        if [ "$code" = "404" ]; then pass "portal on: the public door is still 404"; else fail "the public door answered $code with a login header - it must be 404"; fi
    else
        pass "portal off: nothing but this machine reaches the viewer"
    fi

    section "The real app against the running service"
    if [ -n "$BROWSER" ]; then
        T="$(mktemp -d)"
        cp web/tests/probe.html "$T/index.html"
        curl -s http://127.0.0.1:"${KNOCKBOT_PORT:-8787}"/app.js > "$T/app.js"
        curl -s http://127.0.0.1:"${KNOCKBOT_PORT:-8787}"/style.css > "$T/style.css"
        ( cd "$T" && exec python3 -m http.server 8132 --bind 127.0.0.1 >/dev/null 2>&1 ) &
        WEB=$!
        sleep 1
        LIVE=$(timeout 60 "$BROWSER" --headless=new --no-sandbox --disable-gpu --disable-web-security \
            --user-data-dir="$T/profile" --virtual-time-budget=8000 --dump-dom http://127.0.0.1:8132/ 2>/dev/null \
            | grep -o 'id="result">[^<]*' | tail -1 | sed 's/id="result">//')
        kill $WEB 2>/dev/null
        rm -rf "$T"
        if printf '%s' "$LIVE" | grep -q 'scrolled-to-bottom=true' && printf '%s' "$LIVE" | grep -q 'last-message-clear-of-input=true'; then
            pass "chat opens at its newest message, clear of the box you type in"
        else
            fail "live viewer probe: ${LIVE:-no result}"
        fi
    fi

    section "The public door"
    # Read the status first, then search it. Piping straight into grep -q under
    # pipefail stops reading early, tailscale dies of the broken pipe, and an
    # open door was reported as closed.
    DOOR=$(tailscale funnel status 2>/dev/null || true)
    if command -v tailscale >/dev/null && printf '%s' "$DOOR" | grep -q "Funnel on"; then
        URL=$(printf '%s' "$DOOR" | grep -o 'https://[^ ]*\.ts\.net' | head -1)
        pass "open at $URL/mcp"
        echo "        A request through it logs Tailscale-Funnel-Request; one over the"
        echo "        tailnet does not. That is how you tell a real public test apart."
    else
        pass "closed (remote clients cannot reach KnockBot - this is fine and reversible)"
    fi
fi

section "Result"
if [ $fails -eq 0 ]; then
    echo "  Everything passed."
else
    echo "  $fails failure(s)."
fi
exit $fails
