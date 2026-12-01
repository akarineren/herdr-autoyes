#!/bin/sh
# herdr-autoyes installer (macOS). Builds the daemon, installs the Herdr panel
# and runs the daemon under launchd. `./install.sh uninstall` removes all three;
# your settings and log in ~/.config/autoyes stay.
set -eu
cd "$(dirname "$0")"

JOB="io.github.akarineren.herdr-autoyes"
BIN="$HOME/.local/bin/herdr-autoyes"
MOD="$HOME/.config/herdr-app/mods/autoyes"
PLIST="$HOME/Library/LaunchAgents/$JOB.plist"
DOMAIN="gui/$(id -u)"

# bootout returns before the job is gone; bootstrap right after it fails.
stop() {
	launchctl bootout "$DOMAIN/$JOB" 2>/dev/null || return 0
	i=0
	while launchctl print "$DOMAIN/$JOB" >/dev/null 2>&1 && [ $i -lt 50 ]; do
		sleep 0.1
		i=$((i + 1))
	done
}

stop
if [ "${1:-}" = uninstall ]; then
	rm -rf "$PLIST" "$BIN" "$MOD"
	echo "removed (settings and log kept in ~/.config/autoyes)"
	exit 0
fi

command -v go >/dev/null || { echo "Go is required to build the daemon: https://go.dev/dl/" >&2; exit 1; }
command -v herdr-app >/dev/null || { echo "the Herdr app (herdr-app) is required" >&2; exit 1; }
HC="$(command -v hc || echo "$HOME/.local/bin/hc")"
[ -x "$HC" ] || { echo "hc (herdr-core) not found" >&2; exit 1; }

mkdir -p "$(dirname "$BIN")" "$MOD" "$HOME/.config/autoyes" "$(dirname "$PLIST")"
(cd daemon && go build -trimpath -o "$BIN" .)
cp mods/autoyes/main.js mods/autoyes/mod.json mods/autoyes/shield.svg "$MOD/"

cat >"$PLIST" <<PL
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>$JOB</string>
  <key>ProgramArguments</key><array><string>$BIN</string><string>-hc</string><string>$HC</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardErrorPath</key><string>$HOME/.config/autoyes/daemon.err</string>
</dict></plist>
PL
launchctl bootstrap "$DOMAIN" "$PLIST"
herdr-app check "$MOD"
echo "installed: daemon $BIN (launchd $JOB), panel $MOD"
