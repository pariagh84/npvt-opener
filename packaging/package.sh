#!/bin/bash
# usage: package.sh <source dir> <work dir> <output dmg> [icon artwork]
set -euo pipefail
SRC=$1 WORK=$2 OUT=$3
HERE=$(cd "$(dirname "$0")" && pwd)
STAGE=$(mktemp -d "$WORK/stage.XXXXXX")
APP="$STAGE/NPVT Opener.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" "$STAGE/icon.iconset"

(cd "$SRC" && MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 GOARCH=arm64 GOTOOLCHAIN=go1.27.5 \
  go build -trimpath -ldflags="-s -w" -o "$APP/Contents/MacOS/npvt-opener" ./cmd/npvt-opener)

xcrun swift "$HERE/icon.swift" "$STAGE/icon.png" ${4:+"$4"}
for s in 16 32 128 256 512; do
  sips -z $s $s "$STAGE/icon.png" --out "$STAGE/icon.iconset/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) "$STAGE/icon.png" --out "$STAGE/icon.iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$STAGE/icon.iconset" -o "$APP/Contents/Resources/AppIcon.icns"
cp "$SRC/LICENSE" "$APP/Contents/Resources/LICENSE.txt"
cp "$SRC/LICENSE-MahsaNG_Desktop.txt" "$SRC/LICENSE-WireGuard-Windows.txt" "$APP/Contents/Resources/"

cat > "$APP/Contents/Info.plist" <<'P'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>NPVT Opener</string>
<key>CFBundleDisplayName</key><string>NPVT Opener</string>
<key>CFBundleIdentifier</key><string>local.npvt-opener</string>
<key>CFBundleExecutable</key><string>npvt-opener</string>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>1.5</string>
<key>CFBundleVersion</key><string>4</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>LSApplicationCategoryType</key><string>public.app-category.utilities</string>
<key>NSHighResolutionCapable</key><true/>
<key>CFBundleDocumentTypes</key><array><dict>
  <key>CFBundleTypeName</key><string>NPV Tunnel Config</string>
  <key>CFBundleTypeRole</key><string>Viewer</string>
  <key>LSHandlerRank</key><string>Owner</string>
  <key>LSItemContentTypes</key><array><string>local.npvt-opener.npvt</string></array>
</dict></array>
<key>UTImportedTypeDeclarations</key><array><dict>
  <key>UTTypeIdentifier</key><string>local.npvt-opener.npvt</string>
  <key>UTTypeDescription</key><string>NPV Tunnel Config</string>
  <key>UTTypeConformsTo</key><array><string>public.data</string></array>
  <key>UTTypeTagSpecification</key><dict>
    <key>public.filename-extension</key><array><string>npvt</string></array>
  </dict>
</dict></array>
</dict></plist>
P
codesign --force --sign - "$APP"
codesign --verify --strict "$APP"

mkdir "$STAGE/dmg"
mv "$APP" "$STAGE/dmg/"
ln -s /Applications "$STAGE/dmg/Applications"
hdiutil create -quiet -ov -volname "NPVT Opener" -srcfolder "$STAGE/dmg" -format UDZO "$OUT"
hdiutil verify -quiet "$OUT"
ls -la "$OUT"
echo "app: $STAGE/dmg/NPVT Opener.app"
