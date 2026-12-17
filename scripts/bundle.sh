#!/usr/bin/env bash
# Stage exactly one native app per executable. Run targets sequentially.
set -euo pipefail
cd "$(dirname "$0")/.."
target=${1:-$(go env GOOS)}
output=bin/release
mkdir -p "$output"
stage=installer/payload/app
mkdir "$stage"
trap 'rm -rf "$stage"' EXIT
go mod download
go mod verify
notices() {
    printf 'Cutroom\n\n'
    cat LICENSE
    printf '\nGo\n\n'
    goroot=$(go env GOROOT)
    if command -v cygpath >/dev/null; then goroot=$(cygpath -u "$goroot"); fi
    if [[ -f "$goroot/LICENSE" ]]; then cat "$goroot/LICENSE"; else cat "$goroot/../LICENSE"; fi
    # Include the union of modules linked by the three platforms.
    while read -r mod; do
        dir=$(go list -m -f '{{.Dir}}' "$mod")
        if command -v cygpath >/dev/null; then dir=$(cygpath -u "$dir"); fi
        printf '\n%s\n\n' "$mod"
        if [[ -f "$dir/LICENSE.txt" ]]; then cat "$dir/LICENSE.txt"; else cat "$dir/LICENSE"; fi
    done < <(awk '/^\t[^ ]+ v[0-9]/ {print $1}' go.mod)
}
notices > bin/NOTICES.txt
build() {
    CGO_ENABLED=0 GOOS="$target" GOARCH="$arch" go build -trimpath "$@"
}
case "$target" in
    darwin)
        arch=arm64
        [[ $(go env GOOS)/$(go env GOARCH) == darwin/arm64 ]] || { echo 'Build on Apple silicon'; exit 1; }
        CUTROOM_BUNDLE="$stage" CUTROOM_NOTICES=bin/NOTICES.txt ./scripts/package-mac.sh
        build -ldflags="-s -w" -o "bin/Install Cutroom" ./installer
        codesign --force --sign - "bin/Install Cutroom"
        (cd bin && zip -q -j -FS release/Cutroom-macOS-arm64.zip "Install Cutroom")
        ;;
    linux)
        arch=amd64
        cp bin/NOTICES.txt "$stage/"
        build -tags production,purego -ldflags="-s -w" -o "$stage/cutroom" .
        build -ldflags="-s -w" -o "$output/Cutroom-Setup-Linux-x64.run" ./installer
        ;;
    windows)
        arch=amd64
        cp bin/NOTICES.txt "$stage/"
        build -tags production -ldflags="-s -w -H windowsgui" -o "$stage/Cutroom.exe" .
        build -tags production -ldflags="-s -w" -o "$stage/cutroom-cli.exe" .
        build -ldflags="-s -w" -o "$output/Cutroom-Setup-Windows-x64.exe" ./installer
        ;;
    *) echo 'Use darwin, linux or windows.' >&2; exit 1 ;;
esac
