#!/bin/sh
set -eu
[ "$(uname -s)" = Darwin ] || { echo "macOS is required" >&2; exit 1; }
cd "$(dirname "$0")/.."
make build
bundle="build/HL7 Import Client.app"
mkdir -p "$bundle/Contents/MacOS" "$bundle/Contents/Resources"
cp build/import-client "$bundle/Contents/MacOS/import-client"
cat > "$bundle/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>HL7 Import Client</string>
<key>CFBundleIdentifier</key><string>org.medsoft.hl7-import-client</string>
<key>CFBundleExecutable</key><string>import-client</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
artifact="build/HL7ImportClient-macos-$(uname -m).zip"
ditto -c -k --sequesterRsrc --keepParent "$bundle" "$artifact"
printf 'Unsigned local artifact: %s\n' "$artifact"
