#!/bin/bash
# check.sh <tunnel|window> <linux|windows>: for GitHub's runners, which are
# thrown away afterwards: covers the whole computer for a moment, and opens the
# installed app like a user would.
set -uo pipefail
ID=npvt-opener NAME="NPVT Opener" FILE=internal/ui/testdata/sample.npvt
bad=0; no() { echo "FAIL: $*"; bad=1; }
W="$(mktemp -d)/wintun"; mkdir -p pictures "$W"
[ "$2" = windows ] && (cd "$W/.." && unset CDPATH && 7z x -y -bso0 "$OLDPWD"/build/*portable.zip && cp */wintun.dll wintun/)
if [ "$1" = tunnel ]; then
  if [ "$2" = windows ]; then
    go test -c -o "$W/t.exe" ./internal/fulltunnel && (cd internal/fulltunnel && REAL=all "$W/t.exe" -test.run TestReal -test.v) || bad=1
    go test -c -o "$W/u.exe" ./internal/ui && go build -o "$W/app.exe" ./cmd/npvt-opener && (cd internal/ui && REAL="$(cygpath -w "$W/app.exe")" "$W/u.exe" -test.run TestRealWholeMac -test.v) || bad=1
  else
    go test -c -o "$W/t" ./internal/fulltunnel && (cd internal/fulltunnel && sudo REAL=all "$W/t" -test.run TestReal -test.v) || bad=1
    go test -c -o "$W/u" ./internal/ui && go build -o "$W/app" ./cmd/npvt-opener && (cd internal/ui && sudo REAL="$W/app" "$W/u" -test.run TestRealWholeMac -test.v) || bad=1
  fi
  exit $bad
fi
if [ "$2" = linux ]; then
  export DISPLAY=:77 LANG=C.UTF-8 LIBGL_ALWAYS_SOFTWARE=1
  Xvfb :77 -screen 0 1280x900x24 >/dev/null 2>&1 & sleep 2
  sudo apt-get install -qy ./build/*.deb >/dev/null || { echo "FAIL: does not install"; exit 1; }
  desktop-file-validate "/usr/share/applications/$ID.desktop" || bad=1
  sudo -E env HOME=/root "$ID" $FILE > pictures/log.txt 2>&1 & sleep 8
  import -window root pictures/start.png
  pgrep -x "${ID:0:15}" >/dev/null || { no "ended by itself"; cat pictures/log.txt; }
  sudo -E env HOME=/root timeout 6 "$ID" $FILE || no "runs twice"
  true
  sudo pkill -TERM -x "${ID:0:15}"; sleep 3; pgrep -x "${ID:0:15}" >/dev/null && no "does not close"
  ip route get 1.1.1.1 | grep -q vpnapp && no "the tunnel stays"
else
  # The runner has no graphics card, so Mesa draws instead. Users do not need it.
  curl -fsSL --retry 4 -o "$W/m.7z" https://github.com/pal1000/mesa-dist-win/releases/download/26.3.3/mesa3d-26.3.3-release-msvc.7z && echo "13e1eac06eae95235d9fc539479e76249aae620073db2a9f3724c25a4d92f48c  $W/m.7z" | sha256sum -c --quiet - && (cd "$W" && 7z x -y -bso0 m.7z) || no "no Mesa"
  MESA="$(cygpath -w "$W/x64")" powershell -NoProfile -File packaging/check.ps1 -Name "$NAME" -Id "$ID" -Setup "$(cygpath -w "$PWD"/build/*setup.exe)" -File "$FILE" || bad=1
fi
exit $bad
