#!/bin/bash
# Restart the fusion container (so no old Fusion survives), start Fusion with the FusionJobs add-in,
# and wait until the add-in answers.
set -u
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ALIVE="$ROOT/data/work/_jobs_alive.txt"
podman restart -t 20 fusion >/dev/null
rm -f "$ALIVE"
mkdir -p "$ROOT/data/work" "$ROOT/.local"
(nohup distrobox enter fusion -- bash -c '
export DISPLAY=:0 XAUTHORITY=$(ls /run/host/run/user/$(id -u)/xauth_* | head -1) XDG_RUNTIME_DIR=/run/user/$(id -u)
export WINEPREFIX=$HOME/.autodesk_fusion/wineprefixes/default WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml=" DXVK_LOG_LEVEL=none
cd ~; wine "$(find $WINEPREFIX -name Fusion360.exe | head -1)"' > "$ROOT/.local/fusion-run.log" 2>&1 &)
end=$((SECONDS + 300))
until [ -s "$ALIVE" ] && [ -n "$(find "$ALIVE" -mmin -1)" ]; do
  [ $SECONDS -ge $end ] && { echo "Fusion or the add-in did not start"; exit 1; }
  sleep 3
done
echo "Fusion is up; FusionJobs answers"
