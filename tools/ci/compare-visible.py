"""Validate ABBA samples and report per-runner process totals in the job summary."""
import json
import math
import os
from pathlib import Path
from statistics import mean
import sys


def comparison(lines, profile=False):
    runs = [json.loads(line[8:]) for line in lines if line.startswith("VISIBLE ")]
    order = ["baseline", "candidate"] if not profile else ["candidate", "baseline"]
    if [(r["trial"], r["build"]) for r in runs] != list(enumerate(order + order[::-1], 1)):
        raise ValueError("expected four ordered 2.0 and candidate trials")
    yield "| View | Metric | 2.0 | Candidate | Change |"
    yield "| --- | --- | ---: | ---: | ---: |"
    modes = ["idle", "compact", "expanded"]
    if profile:
        modes.append("rewound")
    for mode in modes:
        phases = [r[mode] for r in runs]
        if min(p["seconds"] for p in phases) < (16 if mode == "idle" else 26):
            raise ValueError(f"short {mode} sample")
        fields = [("total", "rss_mib", "Resident MiB"),
                  ("total", "cpu_pct_one_core", "CPU % of one core")]
        if "mcycles_per_second" in phases[0]["total"] or profile:
            for role in ("owner", "gui"):
                fields.extend([(role, "cpu_pct_one_core", role + " CPU %"),
                               (role, "mcycles_per_second", role + " Mcycles/s")])
        if profile:
            fields.append((None, "ui_fps", "UI frames/s"))
        for role, metric, label in fields:
            values = [(p[role] if role else p)[metric] for p in phases]
            if not all(math.isfinite(v) and v >= 0 for v in values):
                raise ValueError(f"invalid {metric} for {mode}")
            baseline = mean(v for r, v in zip(runs, values) if r["build"] == "baseline")
            candidate = mean(v for r, v in zip(runs, values) if r["build"] == "candidate")
            yield f"| {mode} | {label} | {baseline:.2f} | {candidate:.2f} | {candidate-baseline:+.2f} |"


if __name__ == "__main__":
    profile = sys.argv[2:] == ["--windows-profile"]
    with Path(sys.argv[1]).open(encoding="utf-8", errors="replace") as log:
        table = "\n".join(comparison(log, profile))
    print(table)
    if "GITHUB_STEP_SUMMARY" in os.environ:
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as output:
            title = "Windows diagnostics, expanded live then delayed" if profile else "Playback compared with 2.0.0"
            print("### " + title, table, sep="\n\n", file=output)
            print("\nMean of two trials each. Owner and GUI combined. Resident memory uses "
                  "working set on Windows. CPU changes are percentage points.", file=output)
