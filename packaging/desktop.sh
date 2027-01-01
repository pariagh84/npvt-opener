#!/bin/bash
# desktop.sh <linux|windows> <amd64|arm64>: makes the packages in build/, on that system.
set -euo pipefail
cd "$(dirname "$0")/.."
SYS=$1 ARCH=$2 ROOT=$PWD
ID=npvt-opener NAME="NPVT Opener" VERSION=1.4.0 CMD=cmd/npvt-opener REPO=npvt-opener FILES=1 ABOUT="Opens NPV Tunnel .npvt files and covers every app"
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
mkdir -p build
D="$T/$ID"; mkdir -p "$D/licenses"
cp LICENSE "$D/licenses/LICENSE.txt"; cp LICENSE-MahsaNG_Desktop.txt LICENSE-WireGuard-Windows.txt "$D/licenses/"
if [ "$SYS" = windows ]; then
  (cd "$CMD" && go run github.com/tc-hib/go-winres@v0.3.3 simply --arch "$ARCH" --icon "$(cygpath -w "$ROOT/packaging/icon.ico")" --manifest gui --product-name "$NAME" --file-description "$NAME" --product-version "$VERSION.0" --file-version "$VERSION.0" --original-filename "$ID.exe")
  CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -H windowsgui -extldflags=-static" -o "$D/$ID.exe" "./$CMD"
  rm -f "$CMD"/rsrc_windows_*.syso
  curl -fsSL --retry 4 -o "$T/w.zip" https://www.wintun.net/builds/wintun-0.14.1.zip
  echo "07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51  $T/w.zip" | sha256sum -c --quiet -
  (cd "$T" && 7z x -y -bso0 w.zip)
  cp "$T/wintun/bin/$ARCH/wintun.dll" "$D/"; cp "$T/wintun/LICENSE.txt" "$D/licenses/wintun.txt"
  (cd "$T" && 7z a -tzip -mx=9 -bso0 "$ROOT/build/$ID-$VERSION-windows-$ARCH-portable.zip" "$ID")
  ISCC=$(ls "/c/Program Files (x86)/Inno Setup 6/ISCC.exe" "/c/Program Files/Inno Setup 6/ISCC.exe" 2>/dev/null | head -1 || true)
  MSYS2_ARG_CONV_EXCL='*' "$ISCC" /Qp "/DName=$NAME" "/DId=$ID" "/DVersion=$VERSION" "/DAbout=$ABOUT" "/DArch=$ARCH" "/DSource=$(cygpath -w "$D")" "/DOut=$(cygpath -w "$ROOT/build")" "/DIcon=$(cygpath -w "$ROOT/packaging/icon.ico")" "/DFiles=$FILES" "$(cygpath -w packaging/windows.iss)"
else
  CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o "$D/$ID" "./$CMD"
  cp internal/ui/icon.png "$D/"
  printf '%s %s\n\nRun ./%s. It needs OpenGL and polkit:\n  Debian, Ubuntu, Mint: sudo apt install libgl1 pkexec zenity\n  Fedora:               sudo dnf install mesa-libGL polkit zenity\n  Arch:                 sudo pacman -S libglvnd polkit zenity\n' "$NAME" "$VERSION" "$ID" > "$D/README.txt"
  tar -C "$T" --owner=0 --group=0 -czf "build/$ID-$VERSION-linux-$ARCH.tar.gz" "$ID"
  rm "$D/README.txt" "$D/icon.png"
  P="$T/deb"; mkdir -p "$P/DEBIAN" "$P/opt" "$P/usr/bin" "$P/usr/share/applications" "$P/usr/share/icons/hicolor/512x512/apps" "$P/usr/share/doc/$ID"
  cp -r "$D" "$P/opt/$ID"; ln -s "/opt/$ID/$ID" "$P/usr/bin/$ID"
  cp internal/ui/icon.png "$P/usr/share/icons/hicolor/512x512/apps/$ID.png"
  cat LICENSE LICENSE-MahsaNG_Desktop.txt > "$P/usr/share/doc/$ID/copyright"
  MIME=""; [ "$FILES" = 1 ] && MIME="MimeType=application/x-npvt;"
  printf '[Desktop Entry]\nType=Application\nName=%s\nComment=%s\nExec=/opt/%s/%s %%F\nIcon=%s\nTerminal=false\nCategories=Network;\nStartupWMClass=%s\n%s\n' "$NAME" "$ABOUT" "$ID" "$ID" "$ID" "$NAME" "$MIME" > "$P/usr/share/applications/$ID.desktop"
  if [ "$FILES" = 1 ]; then
    mkdir -p "$P/usr/share/mime/packages"
    printf '<?xml version="1.0"?>\n<mime-info xmlns="http://www.freedesktop.org/standards/shared-mime-info"><mime-type type="application/x-npvt"><comment>NPV Tunnel configuration</comment><glob pattern="*.npvt"/></mime-type></mime-info>\n' > "$P/usr/share/mime/packages/$ID.xml"
  fi
  find "$P" -type d -exec chmod 755 {} +; find "$P" -type f -exec chmod 644 {} +; chmod 755 "$P/opt/$ID/$ID"
  cat > "$P/DEBIAN/control" <<C
Package: $ID
Version: $VERSION
Architecture: $ARCH
Maintainer: pariagh84 <180170336+pariagh84@users.noreply.github.com>
Installed-Size: $(du -sk "$P/opt" | cut -f1)
Depends: libc6, libgl1, libx11-6, pkexec | policykit-1
Recommends: zenity | kdialog
Section: net
Priority: optional
Homepage: https://github.com/pariagh84/$REPO
Description: $ABOUT
C
  dpkg-deb --root-owner-group -Zxz --build "$P" "build/${ID}_${VERSION}_$ARCH.deb" >/dev/null
fi
ls -la build
