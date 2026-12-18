#!/usr/bin/env bash
# Stage the desktop module separately from the Linux and cross-build trees.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
mkdir -p build/native-ci/{logs,artifacts} build/native-desktop/include
cp tools/ci/tone.mp3 build/native-ci/
# A fresh runner has no previous copies. Drop stale Go sources on local reruns.
find build/native-desktop -maxdepth 1 -type f -name '*.go' -delete
cp tools/desktop/*.go tools/desktop/VERSION tools/desktop/go.{mod,sum} tools/desktop/yakker.{svg,desktop} stations.json build/native-desktop/
cp tools/go-player/{player,output,environment,commands,listen,library}.go tools/go-player/host_*.go build/native-desktop/
cd build/native-desktop
go mod edit -replace=github.com/joega/yakker/tools/go-player=../../tools/go-player
go run ../../tools/desktop/thumbnails/main.go "$root"
go mod download github.com/gen2brain/malgo
header=$(go list -m -f '{{.Dir}}' github.com/gen2brain/malgo)
if command -v cygpath >/dev/null; then header=$(cygpath -u "$header"); fi
# Copy the header because Windows checkouts may not permit symlinks.
cp -f "$header/miniaudio.h" include/
bash ../../tools/go-player/stage-mp3.sh include --copied
