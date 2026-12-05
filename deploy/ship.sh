#!/usr/bin/env bash
# Ship this tree to a KnockBot server.
#
# The agent that watches KnockBot cannot do this, and that is not a policy - it
# is the shape of the thing. Swapping the binary restarts the service, and the
# service is the process the agent is running inside: it would die mid-sentence
# and never report whether it worked. So the last step belongs to something
# outside, and this is that something.
#
#   ./deploy/ship.sh                 # to the default host, after a green verify
#   ./deploy/ship.sh --host other    # somewhere else
#   ./deploy/ship.sh --skip-verify   # you have just run it yourself
#
# It refuses to ship a dirty tree or a red suite. Both refusals have been earned:
# the first makes the commit on the box a lie about what is running, and the
# second is how "it is deployed" and "it works" come apart.
set -uo pipefail

HOST="${KNOCKBOT_HOST:-homeserver}"
REMOTE_BIN="/srv/knockbot/home/bin/knockbot"
# The bare repository on the far side, and the clone that pulls from it.
#
# Both are part of shipping, not an afterthought. The service reads its own
# history out of that clone to answer "what changed since you last looked", so a
# binary that lands without the commit landing beside it produces an update
# notice that says it cannot tell - which is the notice being right about a
# deploy that was half done.
MIRROR="${KNOCKBOT_MIRROR:-/workspace/knockbot/KnockBot.git}"
SRC="${KNOCKBOT_SRC:-Work/KnockBot}"
SKIP_VERIFY=0
FORCE_DIRTY=0

while [ $# -gt 0 ]; do
    case "$1" in
        --host) HOST="$2"; shift 2 ;;
        --skip-verify) SKIP_VERIFY=1; shift ;;
        --allow-dirty) FORCE_DIRTY=1; shift ;;
        -h|--help) sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) echo "unknown option: $1" >&2; exit 2 ;;
    esac
done

cd "$(dirname "$0")/.." || exit 1
# The same go verify.sh uses. Without this the suite passed, exported its PATH
# into a subshell that exited, and the build below failed on the toolchain that
# had just been found.
. ./toolchain.sh
say()  { printf '\n\033[1m%s\033[0m\n' "$*"; }
ok()   { printf '  \033[32m✓\033[0m  %s\n' "$*"; }
bad()  { printf '  \033[31m✗\033[0m  %s\n' "$*"; exit 1; }

say "What is being shipped"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null)" || bad "not a git repository"
SUBJECT="$(git log -1 --format=%s)"
BRANCH="$(git rev-parse --abbrev-ref HEAD)"
if [ -n "$(git status --porcelain)" ]; then
    if [ "$FORCE_DIRTY" = 0 ]; then
        git status --short | sed 's/^/      /'
        bad "the tree is dirty — what lands on $HOST would not match $COMMIT. Commit, or --allow-dirty"
    fi
    COMMIT="$COMMIT-dirty"
fi
ok "$COMMIT ($BRANCH) — $SUBJECT"

if [ "$SKIP_VERIFY" = 0 ]; then
    say "Proving it first"
    if ./verify.sh >/tmp/knockbot-ship-verify.log 2>&1; then
        ok "verify.sh is green"
    else
        tail -25 /tmp/knockbot-ship-verify.log | sed 's/^/      /'
        bad "verify.sh is red — see /tmp/knockbot-ship-verify.log"
    fi
fi

say "Building"
# The commit goes into the binary so the running service can say what it is,
# which is what makes "here is what changed since your last look" possible at
# all. Without it a build is a modification time and nothing can be said about
# it beyond that it is different.
CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.buildCommit=$COMMIT" \
    -o /tmp/knockbot-ship ./cmd/knockbot || bad "build failed"
ok "$(du -h /tmp/knockbot-ship | cut -f1) static binary"

say "The commit, to where $HOST can read it"
# Pushed as main, whatever branch it was built from.
#
# This used to push the current branch's own ref, and shipping from a branch then
# moved the binary and left the clone alone: the far side fast-forwards the clone's
# `main` from its upstream, so a branch landing in the mirror moved nothing the clone
# follows. The result is a new binary over stale source, and a codebase job still cut
# from the old base. Both sessions working on this hit it on the same day, one of them
# without noticing until the next ship happened to come from main.
#
# main on the mirror means "what is deployed", which is not the same claim as main on
# GitHub, and that is the point of having two. It also stops the mirror accumulating a
# branch for every ship from whoever happened to do it.
# Pushed once, and the output kept, because the two ways this fails need different
# answers and running it twice to find out which is how you get a push that fails and
# then quietly succeeds.
PUSH_OUT="$(git push "ssh://$HOST/${MIRROR#/}" "HEAD:main" 2>&1)"
if [ $? -eq 0 ]; then
    ok "$COMMIT pushed to $MIRROR as main"
elif printf '%s' "$PUSH_OUT" | grep -qi 'non-fast-forward\|rejected\|fetch first'; then
    bad "the mirror's main is ahead of what you are shipping, so this would rewind the
      record of what is deployed. Something else shipped since, or this tree is behind.
      Fetch and look rather than forcing it."
else
    printf '      could not push to %s, so the update notice will not be able to say\n' "$MIRROR"
    printf '      what changed and a codebase job will be cut from whatever the clone has:\n'
    printf '%s\n' "$PUSH_OUT" | sed 's/^/        /' | head -4
fi

say "Shipping to $HOST"
scp -q /tmp/knockbot-ship "$HOST:$REMOTE_BIN.new" || bad "could not copy to $HOST"
ok "copied"

# Swapped and restarted in one go on the far side. A swap that succeeds and a
# restart that does not is the worst of the three outcomes: the new binary is in
# place and the old one is still serving, and nothing on either machine says so.
ssh "$HOST" "
    set -e
    chmod 755 '$REMOTE_BIN.new'
    mv '$REMOTE_BIN.new' '$REMOTE_BIN'
    # The source, before the restart. The service reads its own history out of
    # this clone the moment it comes up, and a fetch that happens afterwards is
    # a fetch that happens too late for the first person to look.
    if [ -d \"\$HOME/$SRC/.git\" ]; then
        git -C \"\$HOME/$SRC\" fetch --quiet --all --tags 2>/dev/null || true
        # And move the branch, not only the remote-tracking ref. A fetch is
        # enough for the service to read its own history, and not enough for a
        # worktree: a codebase job is cut from \"main\", which is the clone's own
        # branch and stays where it was until something moves it. t0066 started
        # from a base three commits behind on a clone that had just fetched.
        # Fast-forward only, and only when nothing is half-done in there.
        if [ -z \"\$(git -C \"\$HOME/$SRC\" status --porcelain)\" ]; then
            git -C \"\$HOME/$SRC\" merge --quiet --ff-only @{u} 2>/dev/null || true
        fi
    fi
    systemctl --user restart knockbot
" || bad "the swap or the restart failed — ssh $HOST and check: systemctl --user status knockbot"
ok "swapped, source fetched, restarting"

say "Is it actually up"
# Asked of the service rather than of systemd. "active" means the process exists;
# it does not mean it answers, and a binary that starts and then fails to open
# its port is active for about five seconds at a time, for ever.
for i in $(seq 1 15); do
    if ssh "$HOST" 'set -a; . ~/.config/knockbot/knockbot.env; set +a
                    curl -fsS -m 3 "http://127.0.0.1:${KNOCKBOT_PORT}/healthz"' >/tmp/knockbot-ship-health 2>/dev/null; then
        ok "healthz: $(cat /tmp/knockbot-ship-health)"
        say "Live"
        printf '  %s is running %s\n\n' "$HOST" "$COMMIT"
        exit 0
    fi
    sleep 2
done
ssh "$HOST" 'journalctl --user -u knockbot -n 20 --no-pager' 2>/dev/null | sed 's/^/      /'
bad "it never answered healthz — the log above is the last 20 lines"
