#!/usr/bin/env bash
# Linux only. Run tools/desktop/build.sh gio-test first to stage the current code.
# These assertions describe the desired behavior. Expect failures on Beta 2.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
cd "$root/build/desktop"
core="$root/build/go-player/native"
export CGO_ENABLED=1 CGO_CPPFLAGS="-I$core/include -I$core/include/opus" CGO_LDFLAGS="-L$core/lib"
overlay=$(mktemp)
trap 'rm -f "$overlay"' EXIT
python3 - "$here" >"$overlay" <<'PY'
from pathlib import Path
import json, sys
files = {str(Path.cwd() / ("audit_" + p.stem)): str(p)
         for p in Path(sys.argv[1]).glob("*_test.go.in")}
assert files
print(json.dumps({"Replace": files}))
PY
go test -overlay="$overlay" -tags 'gio netgo osusergo novulkan' -count=1 -run '^TestAudit' -v .
