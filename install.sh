#!/usr/bin/env bash
# notification_client installer - self-contained build, aimed at tiling-WM + mako users.
#
# Usage:
#   ./install.sh [tarball-or-extracted-dir] [--prefix DIR] [--no-systemd]
#                [--repo OWNER/NAME] [--tag vX.Y.Z]
#
# Package sources are tried in this order:
#   1. files sitting next to this script (run from inside an extracted tar.gz)
#   2. a tarball or directory given as an argument
#   3. a GitHub release download (needs a public repo, or GITHUB_TOKEN for private)
#
# The installer never touches your mako config; it only prints a criteria example.
set -euo pipefail

REPO="sh-sunfaded/notification_client"
TAG="latest"
PREFIX="$HOME/.local"
SYSTEMD=1
SRC=""

usage() {
  sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
  case "$1" in
    --prefix) PREFIX="$2"; shift 2 ;;
    --repo)   REPO="$2"; shift 2 ;;
    --tag)    TAG="$2"; shift 2 ;;
    --no-systemd) SYSTEMD=0; shift ;;
    -h|--help) usage; exit 0 ;;
    *) if [ -n "$SRC" ]; then echo "install.sh: unexpected extra argument: $1" >&2; exit 2; fi; SRC="$1"; shift ;;
  esac
done

say()  { printf '[install] %s\n' "$*"; }
warn() { printf '[install] WARNING: %s\n' "$*" >&2; }
die()  { printf '[install] ERROR: %s\n' "$*" >&2; exit 1; }

# ---------- architecture ----------
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64)           RID="linux-x64" ;;
  aarch64|arm64)     RID="linux-arm64" ;;
  *) die "unsupported architecture: $ARCH (this build ships linux-x64 and linux-arm64)" ;;
esac

if ldd --version 2>&1 | grep -qi musl; then
  die "musl-based libc detected (Alpine etc.). These builds are glibc-linked; ask the maintainer for a linux-musl-x64 build."
fi

# ---------- locate the package ----------
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
WORK=""

if [ -n "$SRC" ] && [ -d "$SRC" ]; then
  WORK="$SRC"
elif [ -n "$SRC" ] && [ -f "$SRC" ]; then
  WORK="$(mktemp -d)"
  tar -xzf "$SRC" -C "$WORK"
elif [ -f "$SCRIPT_DIR/notification_client" ]; then
  WORK="$SCRIPT_DIR"
else
  command -v curl >/dev/null 2>&1 || die "curl is required for release downloads, or pass the tar.gz as an argument"
  if [ "$TAG" = "latest" ]; then
    URL="https://github.com/$REPO/releases/latest/download/notification_client-$RID.tar.gz"
  else
    URL="https://github.com/$REPO/releases/download/$TAG/notification_client-$RID.tar.gz"
  fi
  say "downloading $URL"
  WORK="$(mktemp -d)"
  CURL_ARGS=(-sSfL)
  if [ -n "${GITHUB_TOKEN:-}" ]; then CURL_ARGS+=(-H "Authorization: Bearer $GITHUB_TOKEN"); fi
  if ! curl "${CURL_ARGS[@]}" -o "$WORK/pkg.tar.gz" "$URL"; then
    die "download failed. If the repo is private, pass GITHUB_TOKEN, or hand over the tar.gz directly: ./install.sh notification_client-$RID.tar.gz"
  fi
  tar -xzf "$WORK/pkg.tar.gz" -C "$WORK"
fi

BIN="$WORK/notification_client"
[ -f "$BIN" ] || die "notification_client binary not found in the package ($WORK)"

# ---------- install ----------
DEST="$PREFIX/opt/notification_client"
mkdir -p "$DEST"
install -m 0755 "$BIN" "$DEST/notification_client"
say "installed: $DEST/notification_client ($RID, self-contained, no .NET runtime needed)"

# ---------- config ----------
CONF_DIR="$HOME/.config/notification_client"
mkdir -p "$CONF_DIR"
chmod 700 "$CONF_DIR" 2>/dev/null || true
if [ -f "$CONF_DIR/config.json" ]; then
  say "config exists: $CONF_DIR/config.json (kept untouched)"
elif [ -f "$WORK/config.example.json" ]; then
  install -m 600 "$WORK/config.example.json" "$CONF_DIR/config.json"
  say "created: $CONF_DIR/config.json (edit guild_id, or use: $DEST/notification_client config set)"
fi

# ---------- systemd user unit ----------
if [ "$SYSTEMD" = 1 ]; then
  if command -v systemctl >/dev/null 2>&1 && systemctl --user >/dev/null 2>&1; then
    UNIT_SRC="$WORK/notification-client.service"
    if [ -f "$UNIT_SRC" ]; then
      mkdir -p "$HOME/.config/systemd/user"
      install -m 644 "$UNIT_SRC" "$HOME/.config/systemd/user/notification-client.service"
      systemctl --user daemon-reload 2>/dev/null || true
      say "systemd user unit installed (not enabled yet)"
    fi
  else
    warn "no systemd user session available - skipped the unit. Start the binary from your compositor autostart instead."
  fi
fi

# ---------- dependency checks ----------
if ! command -v notify-send >/dev/null 2>&1; then
  warn "notify-send not found - notifications cannot be shown. Install libnotify with your package manager:"
  if command -v apt >/dev/null 2>&1; then          echo "    sudo apt install libnotify-bin"
  elif command -v pacman >/dev/null 2>&1; then     echo "    sudo pacman -S libnotify"
  elif command -v dnf >/dev/null 2>&1; then       echo "    sudo dnf install libnotify"
  elif command -v zypper >/dev/null 2>&1; then     echo "    sudo zypper install libnotify"
  elif command -v xbps-install >/dev/null 2>&1; then echo "  sudo xbps-install libnotify"
  elif command -v nix-env >/dev/null 2>&1; then    echo "    nix-env -iA nixos.libnotify  (or add libnotify to your NixOS configuration)"
  else                                             echo "    (install libnotify / libnotify-bin)"
  fi
fi
command -v xdg-open >/dev/null 2>&1 \
  || warn "xdg-open not found - the Open action on notifications will not work"

if command -v pgrep >/dev/null 2>&1; then
  if ! pgrep -x mako >/dev/null 2>&1 \
     && ! pgrep -x dunst >/dev/null 2>&1 \
     && ! pgrep -x swaync >/dev/null 2>&1; then
    warn "no notification daemon (mako/dunst/swaync) is running. Start one under your compositor."
  fi
fi

# ---------- mako criteria example (print only, never written) ----------
cat <<'MAKOEOF'

mako criteria example (printed only - your mako config is never touched):
  [app-name="manybot-notify"]
  border-color=#5865F2
  default-timeout=0     # 0 = stay until clicked; use 10000 for 10 seconds

MAKOEOF

# ---------- next steps ----------
cat <<EOF
Done. Next steps:

  1) store your API key:
       printf '%s' 'mbk_YOUR_KEY' > $CONF_DIR/manybot_key.secret
       chmod 600 $CONF_DIR/manybot_key.secret

  2) set the guild to watch (and tune anything else):
       $DEST/notification_client config set guild_id YOUR_GUILD_ID
       $DEST/notification_client config list

  3) test one poll without sending notifications:
       NOTIFICATION_CLIENT_KEY_FILE=$CONF_DIR/manybot_key.secret $DEST/notification_client --once --dry-run

  4) enable the service:
       systemctl --user enable --now notification-client.service
EOF
