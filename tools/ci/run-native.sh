#!/usr/bin/env bash
set -euo pipefail

# Also usable on a supported developer host; no compositor or session bus needed.
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
mkdir -p build/native-ui
python3 - <<'PY' > build/native-ui/runtime.json
import json, os, subprocess
from pathlib import Path
def command(*args):
    return subprocess.check_output(args, text=True, stderr=subprocess.STDOUT).strip()
print(json.dumps({"omarchyPath":os.environ.get("OMARCHY_PATH", "/usr/share/omarchy"),
                  "lock":json.loads(Path("tools/ci/native-runtime.json").read_text()),
                  "packages":command("pacman","-Q","quickshell","qt6-base","qt6-declarative","ffmpeg","mpv"),
                  "go":command("go","version")}, indent=2))
PY
result=0
for suite in full compact metadata-recovery; do
  options=()
  if [[ "$suite" == compact ]]; then options+=(--compact); fi
  if [[ "$suite" == metadata-recovery ]]; then options+=(--metadata-recovery); fi
  if ! python3 tools/test-recordings-ui.py "${options[@]}" --output "build/native-ui/$suite" > "build/native-ui/$suite-run.log" 2>&1; then
    result=1
  fi
  cat "build/native-ui/$suite-run.log"
done
exit "$result"
