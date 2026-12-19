"""Counter arithmetic and order checks for paired window measurements."""
import json
from pathlib import Path
from runpy import run_path
import unittest

from visible_metrics import Counters, summarize

comparison = run_path(str(Path(__file__).with_name("compare-visible.py")))["comparison"]


class WindowMetrics(unittest.TestCase):
    def test_cpu_and_cycles(self):
        # Give each process an unrelated non-zero starting counter.
        rows = [(i, Counters(1048576, 11 + .02*i, 0, 190 + 7_000_000*i, 10 + .01*i),
                 Counters(2097152, 30 + .05*i, 0, 940 + 8_000_000*i, 15 + .02*i))
                for i in (0, 1, 3)]
        result = summarize(rows)
        self.assertEqual(result["owner"]["mcycles_per_second"], 7)
        self.assertEqual(result["gui"]["mcycles_per_second"], 8)
        self.assertEqual(result["total"]["mcycles_per_second"], 15)
        self.assertEqual(result["total"]["cpu_pct_one_core"], 7)
        self.assertEqual(result["total"]["kernel_pct"], 3)
        self.assertEqual(result["total"]["user_pct"], 4)

    def test_reversed_diagnostic_order(self):
        rows = []
        for i, build in enumerate(("candidate", "baseline", "baseline", "candidate"), 1):
            rate = 5 if build == "baseline" else 2
            process = dict(cpu_pct_one_core=rate, mcycles_per_second=rate * 10)
            phase = dict(seconds=29, owner=process, gui=process, ui_fps=1,
                         total=dict(cpu_pct_one_core=2*rate, rss_mib=100))
            rows.append("VISIBLE " + json.dumps(dict(trial=i, build=build, idle=phase,
                                                     compact=phase, expanded=phase, rewound=phase)))
        table = list(comparison(rows, profile=True))
        self.assertIn("| rewound | gui Mcycles/s | 50.00 | 20.00 | -30.00 |", table)
        with self.assertRaises(ValueError):
            list(comparison(rows))
        with self.assertRaises(ValueError):
            list(comparison(rows[:-1], profile=True))


if __name__ == "__main__":
    unittest.main()
