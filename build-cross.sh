#!/usr/bin/env bash
# Cross-compile without cgo, generate platform resources in a private build copy.
set -euo pipefail
cd "$(dirname "$0")"
dest="${1:-$PWD/dist}"
mkdir -p "$dest"
dest="$(cd "$dest" && pwd)"
stage="$(mktemp -d "${TMPDIR:-/tmp}/nativeflash-cross.XXXXXXXX")"
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/src"
cp -R go.mod go.sum ./*.go internal "$stage/src/"
cp README.md LICENSE "$stage/"
cd "$stage/src"
FLASH_RESOURCES="$PWD" go test -count=1 -run '^TestIcon$' .
for platform in linux windows; do
 for arch in amd64 arm64; do
  name="NativeFlash-$platform-$arch"
  dir="$stage/$name"
  mkdir "$dir"
  flags="-s -w"
  exe=NativeFlash
  if [[ $platform == windows ]];then
   flags="$flags -H=windowsgui"
   exe=NativeFlash.exe
  else
   cp NativeFlash.png "$dir/"
  fi
  echo "Building $platform/$arch"
  CGO_ENABLED=0 GOOS=$platform GOARCH=$arch go build -trimpath -ldflags="$flags" -o "$dir/$exe" .
  cp "$stage/README.md" "$stage/LICENSE" "$dir/"
  CGO_ENABLED=0 GOOS=$platform GOARCH=$arch go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Dir}}{{end}}{{end}}' . |
  sort -u | while read -r root; do
   [[ -n $root ]] || continue
   for f in LICENSE LICENSE.txt LICENSE.md NOTICE;do
    if [[ -f "$root/$f" ]];then
     printf '\n--- %s ---\n' "$(basename "$root")"
     cat "$root/$f"
    fi
   done
  done > "$dir/ThirdPartyLicenses.txt"
  if [[ $platform == windows ]];then
   (cd "$stage"; zip -q -r "$name.zip" "$name")
   mv "$stage/$name.zip" "$dest/"
  else
   (cd "$stage"; COPYFILE_DISABLE=1 tar -czf "$name.tar.gz" "$name")
   mv "$stage/$name.tar.gz" "$dest/"
  fi
 done
done
