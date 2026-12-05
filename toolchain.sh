# The Go toolchain, wherever this machine keeps it. Sourced, not run.
#
# One copy, on purpose. verify.sh, deploy/ship.sh and install.sh all need a go
# that works, and the discovery lived in verify.sh alone - so `./verify.sh` went
# green, exported its PATH into a subshell that then exited, and ship.sh's own
# `go build` two lines later failed on the very toolchain verify.sh had just
# found. Anything that has to agree in three places stops agreeing in three
# places; this is the one place.
#
# homeserver has no system Go and no passwordless sudo to install one, so it
# lives in /srv/toolchain. A suite that only works when somebody exports
# PATH first is not a suite an agent can run.

# "A working go", not "a go".
#
# This used to ask `command -v go`, which is true for a version manager's shim
# whether or not there is a toolchain behind it. On laptop `go` is a mise shim
# with no global version set: it exists, so discovery was skipped as satisfied,
# and then every go line failed with "No version is set for shim" while the real
# 1.27.1 sat in the list below, never reached. A toolchain is present when it
# runs, not when it exists - and the candidates are tested the same way, because
# an executable file named go is not a go that works.
if ! go version >/dev/null 2>&1; then
    for _kb_go in /srv/toolchain/go/bin /usr/local/go/bin "$HOME/go/bin" \
                  "$HOME/.local/share/mise/installs/go/latest/bin"; do
        if [ -x "$_kb_go/go" ] && "$_kb_go/go" version >/dev/null 2>&1; then
            PATH="$_kb_go:$PATH"
            export PATH
            break
        fi
    done
    unset _kb_go
fi

# Where the build cache goes. /srv is read-only to the service under
# ProtectSystem=strict, so a default cache under $HOME is right on a desktop and
# wrong inside the sandbox; KNOCKBOT_BUILD_DIR names a writable one.
if [ -n "${KNOCKBOT_BUILD_DIR:-}" ]; then
    export GOCACHE="${GOCACHE:-$KNOCKBOT_BUILD_DIR/gocache}"
    export GOPATH="${GOPATH:-$KNOCKBOT_BUILD_DIR/gopath}"
    export TMPDIR="${TMPDIR:-$KNOCKBOT_BUILD_DIR/tmp}"
    mkdir -p "$GOCACHE" "$GOPATH" "$TMPDIR"
fi
