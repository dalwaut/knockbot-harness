#!/usr/bin/env bash
# KnockBot installer.
#
#   ./install.sh                 install and start
#   ./install.sh --tunnel none   skip the tunnel step
#   ./install.sh --portal y|n    KnockBot on your own devices, over Tailscale
#   ./install.sh --uninstall     take it all back off
#
# Installs as a systemd *user* service, so KnockBot runs as you, with your
# Claude login. It survives reboots and logouts. It does not need root.
set -euo pipefail

APP_SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# The Go toolchain, wherever this machine keeps it.
. "$APP_SRC/toolchain.sh"
HOME_DIR="${KNOCKBOT_HOME:-$HOME/.local/share/knockbot}"
CONF_DIR="$HOME/.config/knockbot"
UNIT_DIR="$HOME/.config/systemd/user"
PORT="${KNOCKBOT_PORT:-8787}"
TUNNEL=""
PORTAL=""
ACTION="install"

while [ $# -gt 0 ]; do
    case "$1" in
        --tunnel) TUNNEL="${2:-}"; shift 2 ;;
        --portal) PORTAL="${2:-}"; shift 2 ;;   # y|n, for an install with nobody watching
        --port) PORT="${2:-}"; shift 2 ;;
        --uninstall) ACTION="uninstall"; shift ;;
        -h|--help) sed -n '2,9p' "$0" | sed 's/^# \?//'; exit 0 ;;
        *) echo "unknown option: $1" >&2; exit 2 ;;
    esac
done

say()  { printf '\n\033[1m%s\033[0m\n' "$*"; }
ok()   { printf '  \033[32mok\033[0m    %s\n' "$*"; }
warn() { printf '  \033[33mwarn\033[0m  %s\n' "$*"; }
die()  { printf '  \033[31mfail\033[0m  %s\n' "$*" >&2; exit 1; }

# ---------------------------------------------------------------- uninstall
if [ "$ACTION" = uninstall ]; then
    say "Removing KnockBot"
    systemctl --user disable --now knockbot.service 2>/dev/null && ok "service stopped and disabled" || warn "service was not running"
    rm -f "$UNIT_DIR/knockbot.service" && systemctl --user daemon-reload
    ok "unit removed"
    if command -v tailscale >/dev/null && [ -x "$HOME_DIR/bin/knockbot" ]; then
        "$HOME_DIR/bin/knockbot" door close >/dev/null 2>&1 && ok "tunnel closed"
    fi
    # The portal rides on the same :443 handler; with the funnel gone, take it
    # off the tailnet too rather than leaving a forward to a port with nothing
    # behind it.
    if command -v tailscale >/dev/null && tailscale serve status 2>/dev/null | grep -q "127.0.0.1:$PORT"; then
        tailscale serve --https=443 off >/dev/null 2>&1 && ok "portal closed"
    fi
    echo
    echo "Left in place on purpose:"
    echo "  $HOME_DIR       your workspaces, agents and job history"
    echo "  $CONF_DIR       your config and approval passphrase"
    echo "Delete them by hand if you really mean it."
    exit 0
fi

# ------------------------------------------------------------ prerequisites
say "Checking what's here"

command -v systemctl >/dev/null || die "systemd not found. KnockBot installs as a systemd user service."
ok "systemd"

# Go is needed only to build from source. A release binary needs nothing.
if [ -x "$APP_SRC/knockbot" ]; then
    ok "prebuilt binary"
elif go version >/dev/null 2>&1; then
    # `go version`, not `command -v go`: a mise shim with no version set exists,
    # answers command -v, and then fails at the build.
    ok "go $(go version | cut -d' ' -f3) (will build from source)"
else
    die "no prebuilt binary and no working Go toolchain. Install Go, or download a release."
fi

command -v git >/dev/null || die "git not found - job working copies are git repos"
ok "git $(git --version | cut -d' ' -f3)"

if command -v claude >/dev/null; then
    ok "claude $(claude --version 2>/dev/null | cut -d' ' -f1)"
else
    warn "claude CLI not found. KnockBot needs it to think."
    warn "Install Claude Code and run 'claude' once to sign in, then re-run this."
fi

# ------------------------------------------------------------------ layout
say "Setting up"

mkdir -p "$HOME_DIR/workspaces" "$HOME_DIR/workflows" "$CONF_DIR" "$UNIT_DIR"
chmod 700 "$CONF_DIR"
ok "$HOME_DIR"

# Ship the built-in workflows without overwriting edited ones.
for wf in "$APP_SRC"/workflows/*.json; do
    [ -e "$wf" ] || continue
    cp -n "$wf" "$HOME_DIR/workflows/" 2>/dev/null || true
done
ok "workflows in $HOME_DIR/workflows"

mkdir -p "$HOME_DIR/bin"
if [ -x "$APP_SRC/knockbot" ]; then
    install -m 0755 "$APP_SRC/knockbot" "$HOME_DIR/bin/knockbot"
    ok "binary installed"
else
    ( cd "$APP_SRC" && go build -o "$HOME_DIR/bin/knockbot" ./cmd/knockbot ) || die "build failed"
    ok "built and installed $HOME_DIR/bin/knockbot"
fi
# A copy, not a symlink: an upgrade should be a deliberate act, and a service
# whose binary changes under it is how a deployment silently serves new code.
ln -sfn "$HOME_DIR/bin/knockbot" "$HOME/.local/bin/knockbot" 2>/dev/null && \
    ok "knockbot on your PATH" || warn "~/.local/bin not found; call $HOME_DIR/bin/knockbot directly"

if [ ! -f "$CONF_DIR/approve-secret" ]; then
    python3 -c "import secrets;print(secrets.token_urlsafe(18))" > "$CONF_DIR/approve-secret"
    chmod 600 "$CONF_DIR/approve-secret"
    ok "approval passphrase generated"
else
    ok "approval passphrase already set"
fi

if [ ! -f "$CONF_DIR/knockbot.env" ]; then
    cat > "$CONF_DIR/knockbot.env" <<ENVEOF
# KnockBot service config. Edit, then: systemctl --user restart knockbot
KNOCKBOT_PORT=$PORT
KNOCKBOT_APPROVE_SECRET=$(cat "$CONF_DIR/approve-secret")
ENVEOF
    chmod 600 "$CONF_DIR/knockbot.env"
    ok "config written to $CONF_DIR/knockbot.env"
else
    ok "config already exists (left alone)"
fi

# A desktop entry, so the viewer is in the app menu rather than a command you
# have to remember. Chromium --app gives a window with no tabs and no address
# bar, which is the difference between an application and a page.
APPS="$HOME/.local/share/applications"
mkdir -p "$APPS"
ICONS="$HOME/.local/share/icons/hicolor/scalable/apps"
mkdir -p "$ICONS"
# The mark is Poster's generated icon, frozen. It is a file rather than
# something computed at launch precisely so that it never changes: people find
# an application by its icon, and one that moves is a different application.
cp "$APP_SRC/web/knockbot-icon.svg" "$HOME_DIR/icon.svg"
cp "$APP_SRC/web/knockbot-icon.svg" "$ICONS/knockbot.svg"
cat > "$APPS/knockbot.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=KnockBot
GenericName=Business agents
Comment=Agents that do business work — chat, jobs and approvals
Exec=$HOME/.local/share/knockbot/bin/knockbot open
Icon=$HOME_DIR/icon.svg
Terminal=false
Categories=Utility;
Keywords=agents;jobs;Boxwood;telegram;knock;
StartupNotify=false
StartupWMClass=KnockBot
DESKTOP
command -v update-desktop-database >/dev/null && \
    update-desktop-database "$APPS" >/dev/null 2>&1 || true
ok "in the app menu as KnockBot"

# ----------------------------------------------------------------- service
say "Installing the service"

cp "$APP_SRC/deploy/knockbot.service" "$UNIT_DIR/knockbot.service"
systemctl --user daemon-reload
ok "unit installed"

# Without linger, user services stop when you log out - which defeats the point
# of routines that run while nobody is watching.
if loginctl show-user "$USER" 2>/dev/null | grep -q "Linger=yes"; then
    ok "linger already enabled (survives logout)"
elif loginctl enable-linger "$USER" 2>/dev/null; then
    ok "linger enabled - the service now survives logout and reboot"
else
    warn "could not enable linger. KnockBot will stop when you log out."
    warn "Fix with: sudo loginctl enable-linger $USER"
fi

# enable --now is a no-op on an already-running service, so an upgrade would
# silently keep serving the old binary. Restart explicitly.
systemctl --user enable knockbot.service >/dev/null
systemctl --user restart knockbot.service
sleep 2
if systemctl --user is-active --quiet knockbot.service; then
    ok "knockbot is running on 127.0.0.1:$PORT"
else
    die "service failed to start. See: journalctl --user -u knockbot -n 40"
fi

# ------------------------------------------------------------------ tunnel
say "The front door"

if [ -z "$TUNNEL" ]; then
    echo "  KnockBot needs a public HTTPS address for ChatGPT to reach it."
    echo
    echo "    1) Tailscale Funnel   no router changes, no certificates, free"
    echo "    2) Cloudflare Tunnel  your own domain name"
    echo "    3) None               local only, or you'll wire it up yourself"
    echo
    read -rp "  Which? [1/2/3] " choice
    case "$choice" in
        1) TUNNEL=tailscale ;;
        2) TUNNEL=cloudflare ;;
        *) TUNNEL=none ;;
    esac
fi

case "$TUNNEL" in
    tailscale)
        command -v tailscale >/dev/null || die "tailscale not installed - see https://tailscale.com/download"
        # Through KnockBot rather than tailscale directly: it uses
        # KNOCKBOT_FUNNEL_PORT and refuses to take a front door another service
        # is already using, which a raw `tailscale funnel` would replace without
        # a word.
        "$HOME_DIR/bin/knockbot" door open >/dev/null || die "could not open the door - try: knockbot door open"
        URL="$("$HOME_DIR/bin/knockbot" door status | grep -o 'https://[^ ]*' | head -1)"
        ok "public at $URL/mcp"
        ;;
    cloudflare)
        command -v cloudflared >/dev/null || die "cloudflared not installed - see https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/"
        warn "Cloudflare needs a one-time login and a named tunnel. Not automated yet."
        warn "  cloudflared tunnel login"
        warn "  cloudflared tunnel create knockbot"
        warn "  cloudflared tunnel route dns knockbot mcp.yourdomain.com"
        warn "  cloudflared tunnel run --url http://127.0.0.1:$PORT knockbot"
        ;;
    *)
        ok "no tunnel - KnockBot is reachable on 127.0.0.1:$PORT only"
        ;;
esac

# ------------------------------------------------------------------ portal
# The portal is not the front door. The door is for a connector and faces the
# internet; the portal puts the viewer on your own devices over Tailscale, so
# KnockBot can be opened from a phone on the road. Tailnet only, and only for
# the account this machine belongs to - which is why it can be one question.
say "KnockBot on your phone"

if command -v tailscale >/dev/null; then
    WHO="$("$HOME_DIR/bin/knockbot" portal who 2>/dev/null | head -1 | sed 's/^allowed: //')"
    echo "  Turn on the portal and this same window opens on any device signed"
    echo "  in to your tailnet as ${WHO:-you}. Nothing goes on the public"
    echo "  internet, and any other account gets a 404."
    echo
    if [ -n "$PORTAL" ]; then choice="$PORTAL"; else read -rp "  Turn it on? [Y/n] " choice; fi
    case "$choice" in
        n|N|no|No) ok "portal off - knockbot portal on   turns it on later" ;;
        *) "$HOME_DIR/bin/knockbot" portal on >/dev/null && ok "portal on - $("$HOME_DIR/bin/knockbot" portal status | head -1 | sed 's/^portal OPEN  //')" \
             || warn "could not turn the portal on; try: knockbot portal on" ;;
    esac
else
    ok "no tailscale, so no portal - install tailscale and run: knockbot portal on"
fi

# -------------------------------------------------------------------- done
say "Done"
cat <<DONE
  Status      systemctl --user status knockbot
  Logs        journalctl --user -u knockbot -f
  Restart     systemctl --user restart knockbot
  Remove      $APP_SRC/install.sh --uninstall

  Approval passphrase lives in $CONF_DIR/approve-secret
  You will be asked for it when a client signs in.

  Next: connect ChatGPT - see wiki/04-connecting-chatgpt.md
DONE
