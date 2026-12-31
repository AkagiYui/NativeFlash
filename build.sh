#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
dest=${1:-"$PWD/dist"}
mkdir -p "$dest"
dest="$(cd "$dest" && pwd)"
if [[ -e "$dest/NativeFlash.app" ]]; then echo '目标中已有 NativeFlash.app，请指定一个新目录。' >&2; exit 1; fi
sign_identity="${SIGN_IDENTITY:--}"
notary_profile="${NOTARY_PROFILE:-}"
if [[ -n "$notary_profile" && ( -z "$sign_identity" || "$sign_identity" == "-" ) ]]; then
 echo '启用公证（NOTARY_PROFILE）时必须同时设置 Developer ID 的 SIGN_IDENTITY。' >&2
 exit 1
fi
stage="$(mktemp -d "${TMPDIR:-/tmp}/nativeflash-build.XXXXXXXX")"
trap 'rm -rf "$stage"' EXIT
app="$stage/NativeFlash.app"
bin="$app/Contents/MacOS"
res="$app/Contents/Resources"
mkdir -p "$bin" "$res"
cp Info.plist "$app/Contents/"
cp LICENSE "$res/LICENSE"
plutil -lint "$app/Contents/Info.plist"
FLASH_ICON="$res/AppIcon.icns" go test -run '^TestIcon$' -count=1 .
for arch in arm64 amd64; do
 CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "$stage/$arch" .
done
lipo -create "$stage/arm64" "$stage/amd64" -output "$bin/NativeFlash"
licenses="$res/ThirdPartyLicenses.txt"
go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Dir}}{{end}}{{end}}' . | sort -u | while read -r root; do
 [[ -n "$root" ]] || continue
 for name in LICENSE LICENSE.txt LICENSE.md NOTICE; do
   if [[ -f "$root/$name" ]]; then
     printf '\n--- %s ---\n' "$(basename "$root")"
     cat "$root/$name"
   fi
 done
done >"$licenses"
if [[ "$sign_identity" == "-" ]]; then
 codesign --force --sign - "$app"
else
 codesign --force --options runtime --timestamp --sign "$sign_identity" "$app"
fi
codesign --verify --deep --strict "$app"
if [[ -n "$notary_profile" ]]; then
 notary_zip="$stage/notary-submit.zip"
 ditto -c -k --keepParent "$app" "$notary_zip"
 xcrun notarytool submit "$notary_zip" --keychain-profile "$notary_profile" --wait
 xcrun stapler staple "$app"
 xcrun stapler validate "$app"
 spctl -a -vv -t exec "$app"
fi
ditto "$app" "$dest/NativeFlash.app"
ditto -c -k --keepParent "$dest/NativeFlash.app" "$dest/NativeFlash-macOS-universal.zip"
dmg_stage="$stage/dmg"
mkdir -p "$dmg_stage"
ditto "$dest/NativeFlash.app" "$dmg_stage/NativeFlash.app"
ln -s /Applications "$dmg_stage/Applications"
dmg="$dest/NativeFlash-macOS-universal.dmg"
hdiutil create -volname "NativeFlash" -srcfolder "$dmg_stage" -ov -format UDZO "$dmg" >/dev/null
if [[ "$sign_identity" != "-" ]]; then
 codesign --force --timestamp --sign "$sign_identity" "$dmg"
 if [[ -n "$notary_profile" ]]; then
  xcrun notarytool submit "$dmg" --keychain-profile "$notary_profile" --wait
  xcrun stapler staple "$dmg"
  xcrun stapler validate "$dmg"
 fi
fi
echo "$dest/NativeFlash.app"
