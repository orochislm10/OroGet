#!/bin/sh
# Checks, tests and builds OroGet on Windows (Git Bash): sh build.sh
# Needs Go 1.27 or newer. The result is dist/OroGet (program + extension + texts).
# Another Go: GO=/path/to/go sh build.sh
set -e
cd "$(dirname "$0")/app"
G=${GO:-go}
command -v "$G" >/dev/null || { echo "Go not found: $G (https://go.dev/dl/)" >&2; exit 1; }
export CGO_ENABLED=0 GOOS=windows GOARCH=amd64
# unsafeptr is off: two places in window_windows.go read pointers that Windows itself hands over.
"$G" vet -unsafeptr=false .
"$G" test .
mkdir -p ../dist/OroGet
# -buildvcs=false: the same source gives the same exe, with or without git.
"$G" build -buildvcs=false -trimpath -ldflags "-s -w -H windowsgui" -o ../dist/OroGet/OroGet.exe .
cp ../README.md ../LICENSE ../dist/OroGet/
rm -rf ../dist/OroGet/extension
cp -R ../extension ../dist/OroGet/
sha256sum ../dist/OroGet/OroGet.exe
