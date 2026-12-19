"""Validate ABBA samples and report per-runner process totals in the job summary."""
import json
import math
import os
from pathlib import Path
from statistics import mean
import sys


def comparison(lines):
    runs = [json.loads(line[8:]) for line in lines if line.startswith("VISIBLE ")]
    if [(r["trial"], r["build"]) for r in runs] != [
        (1, "baseline"), (2, "candidate"), (3, "candidate"), (4, "baseline")
    ]:
        raise ValueError("expected four ordered 2.0 and candidate trials")
    yield "| View | Metric | 2.0 | Candidate | Change |"
    yield "| --- | --- | ---: | ---: | ---: |"
    for mode in ("idle", "compact", "expanded"):
        phases = [r[mode] for r in runs]
        if min(p["seconds"] for p in phases) < (16 if mode == "idle" else 26):
            raise ValueError(f"short {mode} sample")
        for metric, label in (("rss_mib", "Resident MiB"), ("cpu_pct_one_core", "CPU % of one core")):
            values = [p["total"][metric] for p in phases]
            if not all(math.isfinite(v) and v >= 0 for v in values):
                raise ValueError(f"invalid {metric} for {mode}")
            baseline = mean((values[0], values[3]))
            candidate = mean(values[1:3])
            yield f"| {mode} | {label} | {baseline:.2f} | {candidate:.2f} | {candidate-baseline:+.2f} |"


if __name__ == "__main__":
    with Path(sys.argv[1]).open(encoding="utf-8", errors="replace") as log:
        table = "\n".join(comparison(log))
    print(table)
    if "GITHUB_STEP_SUMMARY" in os.environ:
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as output:
            print("### Playback compared with 2.0.0\n", table, sep="\n", file=output)
            print("\nMean of two trials each. Owner and GUI combined. Resident memory uses "
                  "working set on Windows. CPU changes are percentage points.", file=output)
