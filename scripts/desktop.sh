#!/bin/bash
set -euo pipefail
version=$(/usr/libexec/PlistBuddy -c 'Print CFBundleShortVersionString' assets/Info.plist)
bundle="build/v$version/声屿.app"
app="$bundle/Contents"
mkdir -p "$app/MacOS" "$app/Resources"
cp assets/Info.plist "$app/"
cp assets/icon.icns "$app/Resources/"
go build -trimpath -ldflags="-s -w" -o "$app/MacOS/shengyu" .
codesign --force --sign - "$bundle"
codesign --verify --deep --strict "$bundle"
