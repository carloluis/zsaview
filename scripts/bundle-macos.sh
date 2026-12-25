#!/bin/sh
# Builds zsaview.app: starts as the overlay until the mode is switched, with menu bar and Dock icons.
# Usage: bundle-macos.sh [DEST.app], relative to the repo root; replaces DEST.
# SIGN_IDENTITY: codesign identity; defaults to ad-hoc ("-").
set -eu

cd "$(dirname "$0")/.."
dest="${1:-build/zsaview.app}"
dest="${dest%/}"
case "$dest" in
*?.app) ;;
*)
	echo "bundle-macos.sh: destination must end in .app, got '$dest'" >&2
	exit 2
	;;
esac
identity="${SIGN_IDENTITY:--}"

# Built aside, so a failed build leaves the existing app alone.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
app="$tmp/zsaview.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
go build -ldflags='-X main.appArgs=--overlay -extldflags=-Wl,-no_warn_duplicate_libraries' -o "$app/Contents/MacOS/zsaview" .

mkdir "$tmp/AppIcon.iconset"
render() { # pixels, iconset name
	sips -s format png -z "$1" "$1" assets/AppIcon.svg --out "$tmp/AppIcon.iconset/icon_$2.png" >/dev/null
}
for size in 16 32 128 256 512; do
	render $size "${size}x${size}"
	render $((size * 2)) "${size}x${size}@2x"
done
iconutil -c icns "$tmp/AppIcon.iconset" -o "$app/Contents/Resources/AppIcon.icns"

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
	<key>CFBundleIconFile</key>
	<string>AppIcon</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
PLIST

codesign --force --deep --sign "$identity" "$app"
mkdir -p "$(dirname "$dest")"
rm -rf "$dest"
mv "$app" "$dest"
echo "built $dest"
