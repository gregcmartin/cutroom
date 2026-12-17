#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
bundle=${CUTROOM_BUNDLE:-bin/Cutroom.app}
app="$bundle/Contents"
mkdir -p "$app/MacOS" "$app/Resources" bin/Cutroom.iconset
go build -trimpath -tags production -ldflags="-s -w" -o "$app/MacOS/Cutroom" .
go run scripts/icon.go bin/Cutroom.iconset
iconutil -c icns bin/Cutroom.iconset -o "$app/Resources/Cutroom.icns"
cat > "$app/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleDisplayName</key><string>Cutroom</string>
<key>CFBundleName</key><string>Cutroom</string>
<key>CFBundleIdentifier</key><string>com.github.gregcmartin.cutroom</string>
<key>CFBundleExecutable</key><string>Cutroom</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleIconFile</key><string>Cutroom</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
PLIST
plutil -lint "$app/Info.plist"
if [ -n "${CUTROOM_NOTICES:-}" ]; then
  cp "$CUTROOM_NOTICES" "$app/Resources/NOTICES.txt"
fi
codesign --force --sign - "$bundle"
codesign --verify --strict "$bundle"
echo "Built $bundle"
