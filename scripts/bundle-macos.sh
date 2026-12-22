#!/bin/sh
# Builds zsaview.app: a menu bar app (no Dock icon) that runs the overlay.
# SIGN_IDENTITY: codesign identity; defaults to ad-hoc ("-"). A stable
# (even self-signed) identity keeps the Input Monitoring grant across rebuilds.
set -eu

cd "$(dirname "$0")/.."
app="${1:-build/zsaview.app}"
identity="${SIGN_IDENTITY:--}"

rm -rf "$app"
mkdir -p "$app/Contents/MacOS"
go build -ldflags='-X main.appArgs=--overlay -extldflags=-Wl,-no_warn_duplicate_libraries' -o "$app/Contents/MacOS/zsaview" .

cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>io.zsaview</string>
	<key>CFBundleName</key>
	<string>zsaview</string>
	<key>CFBundleExecutable</key>
	<string>zsaview</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>1.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
PLIST

codesign --force --deep --sign "$identity" "$app"
echo "built $app"
