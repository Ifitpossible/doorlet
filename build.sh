#!/bin/sh
# Builds every release file into dist/. Needs Go; users of pocketlink do not.
# The same source, Go version and VERSION always give the same files.
set -eu
cd "$(dirname "$0")"
version=${VERSION:-dev}
rm -rf dist
mkdir dist
for target in linux/amd64 linux/arm64 linux/arm linux/386 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64 windows/386; do
    os=${target%/*} arch=${target#*/} ext=
    [ "$os" = windows ] && ext=.exe
    CGO_ENABLED=0 GOARM=6 GOOS=$os GOARCH=$arch \
        go build -trimpath -buildvcs=false -ldflags="-X main.appVersion=$version" -o "dist/pocketlink-$os-$arch$ext" .
done
cd dist
if command -v sha256sum >/dev/null; then sha256sum pocketlink-*; else shasum -a 256 pocketlink-*; fi | sed 's/ \*/  /' > SHA256SUMS
# Each launcher carries its version and checksums, so it can only run these files.
for file in run.sh run.ps1; do
    awk -v version="$version" '
        FNR == NR { sums = sums (NR > 1 ? "\n" : "") $0; next }
        { sub(/@VERSION@/, version); if (i = index($0, "@SUMS@")) $0 = substr($0, 1, i - 1) sums substr($0, i + 6); print }
    ' SHA256SUMS "../$file" > "$file"
done
