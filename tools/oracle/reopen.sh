#!/usr/bin/env bash
# Exports round-tripped corpus workbooks and opens them in desktop Excel via
# WinApps/FreeRDP RemoteApp to verify zero corruption/repair.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
case "$ROOT" in
  "$HOME"/*) REL="${ROOT#"$HOME"/}" ;;
  *)
    echo "reopen.sh: repo must live under \$HOME (FreeRDP home-drive exposes it as \\\\tsclient\\home)" >&2
    exit 1
    ;;
esac

WORK="$ROOT/.oracle-tmp"
EXPORT="$WORK/exported"
rm -rf "$EXPORT"
mkdir -p "$EXPORT"
rm -f "$WORK/reopen-results.json"

RDP_IP="${RDP_IP:-127.0.0.1}"
RDP_PORT="${RDP_PORT:-3389}"
RDP_USER="${RDP_USER:-adib}"
ASKPASS="${FREERDP_ASKPASS:-$HOME/.config/winapps/askpass.sh}"

WIN_REL="${REL//\//\\}"
PS1_WIN="\\\\tsclient\\home\\${WIN_REL}\\tools\\oracle\\reopen.ps1"

go run ./tools/oracle export "$EXPORT"

echo "opening exported workbooks in Excel (user=$RDP_USER, $RDP_IP:$RDP_PORT)..." >&2
FREERDP_ASKPASS="$ASKPASS" timeout "${ORACLE_TIMEOUT:-900}" \
  xfreerdp3 "/v:$RDP_IP:$RDP_PORT" /d:. "/u:$RDP_USER" /cert:tofu +auto-reconnect +home-drive \
  '/app:program:C:\Windows\System32\cmd.exe,cmd:/C powershell.exe -NoProfile -ExecutionPolicy Bypass -File '"$PS1_WIN" \
  /log-level:ERROR >/dev/null 2>&1 || true

if [[ ! -s "$WORK/reopen-results.json" ]]; then
  echo "reopen.sh: Excel produced no reopen-results.json" >&2
  exit 1
fi

go run ./tools/oracle reopen-check "$WORK/reopen-results.json"
