#!/usr/bin/env bash
# Regenerates formula/testdata/*_golden.json from desktop Microsoft Excel running
# in the WinApps Windows VM (see docs/TEST-ORACLE.md and ADR-0007).
#
# Requires: xfreerdp3, a running WinApps Windows VM with Excel installed, and
# ~/.config/winapps/askpass.sh providing the RDP password.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
case "$ROOT" in
  "$HOME"/*) REL="${ROOT#"$HOME"/}" ;;
  *)
    echo "run.sh: repo must live under \$HOME (FreeRDP home-drive exposes it as \\\\tsclient\\home)" >&2
    exit 1
    ;;
esac

WORK="$ROOT/.oracle-tmp"
mkdir -p "$WORK"
rm -f "$WORK/results.json"

RDP_IP="${RDP_IP:-127.0.0.1}"
RDP_PORT="${RDP_PORT:-3389}"
RDP_USER="${RDP_USER:-adib}"
ASKPASS="${FREERDP_ASKPASS:-$HOME/.config/winapps/askpass.sh}"

WIN_REL="${REL//\//\\}"
PS1_WIN="\\\\tsclient\\home\\${WIN_REL}\\tools\\oracle\\oracle.ps1"

go run ./tools/oracle emit "$WORK/manifest.json"

echo "launching Excel oracle in Windows VM (user=$RDP_USER, $RDP_IP:$RDP_PORT)..." >&2
FREERDP_ASKPASS="$ASKPASS" timeout "${ORACLE_TIMEOUT:-900}" \
  xfreerdp3 "/v:$RDP_IP:$RDP_PORT" /d:. "/u:$RDP_USER" /cert:tofu +auto-reconnect +home-drive \
  '/app:program:C:\Windows\System32\cmd.exe,cmd:/C powershell.exe -NoProfile -ExecutionPolicy Bypass -File '"$PS1_WIN" \
  /log-level:ERROR >/dev/null 2>&1 || true

if [[ ! -s "$WORK/results.json" ]]; then
  echo "run.sh: oracle produced no results.json (is the VM awake and Excel installed?)" >&2
  exit 1
fi

go run ./tools/oracle merge "$WORK/manifest.json" "$WORK/results.json"
