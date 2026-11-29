#!/bin/sh
# Builds Grafuria for every supported system and packs each one in a zip
# with the folders it needs (graphs/, algorithms/) and the README and LICENSE.
#
#   ci/build-release.sh v3.0.0        -> dist/grafuria-v3.0.0-<os>-<arch>.zip
#
# Pure Go (no C compiler), so it builds every target from any machine.
set -eu

cd "$(dirname "$0")/.."
VERSION="${1:?usage: ci/build-release.sh VERSION (e.g. v3.0.0)}"
TARGETS="linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64"

rm -rf dist
mkdir -p dist
for target in $TARGETS; do
    os="${target%/*}"
    arch="${target#*/}"
    name="grafuria-$VERSION-$os-$arch"
    exe="grafuria"
    [ "$os" = windows ] && exe="grafuria.exe"

    mkdir -p "dist/$name"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
        -ldflags "-s -w -X main.version=$VERSION" \
        -o "dist/$name/$exe" ./cmd/grafuria
    cp -R graphs algorithms README.md LICENSE "dist/$name/"
    (cd dist && zip -qr "$name.zip" "$name")
    rm -rf "dist/$name"
    echo "dist/$name.zip"
done

(cd dist && sha256sum ./*.zip > SHA256SUMS.txt)
