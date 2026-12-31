"""Offline coverage checks using synthetic request intervals only."""

import json
from pathlib import Path
import random
import re
import subprocess
import sys
import unittest

TOOLS = Path(__file__).resolve().parents[1] / "docs" / "tools"
sys.path.insert(0, str(TOOLS))
from request_windows import measure, timestamp


def row(node, path, second, duration):
    return {"labels": {"instanceId": node}, "timestamp": f"2026-01-01T00:00:{second:02d}Z",
            "httpRequest": {"requestUrl": "https://example.test" + path, "latency": f"{duration}s"}}


class RequestWindows(unittest.TestCase):
    def test_documented_example(self):
        for lang in ("", ".kr"):
            guide = (TOOLS.parent / "operations" / f"costs{lang}.md").read_text(encoding="utf-8")
            example = re.search(r"```json\n(.*?)\n```\n\n```bash\npython3 docs/tools/request_windows", guide, re.S)
            self.assertIsNotNone(example)
            result = measure(json.loads(example[1]))
            self.assertEqual(result["routes"]["game"]["request_seconds"], 7200)
            self.assertEqual(result["instance_seconds"], 4200)

    def test_overlap(self):
        rows = [row("a", "/ws", 0, 20), row("a", "/ws?tab=2", 10, 20),
                row("a", "/api/notifications", 28, 6), row("b", "/api/presence", 10, 2),
                row("a", "/other", 31, 2)]
        report = measure(reversed(rows))
        self.assertEqual(report["instance_seconds"], 36)
        self.assertEqual(report["instances"], 2)
        self.assertEqual(report["routes"]["game"], {
            "requests": 2, "request_seconds": 40, "instance_seconds": 30, "exclusive_seconds": 28})
        self.assertEqual(report["routes"]["notifications"]["exclusive_seconds"], 2)
        self.assertEqual(report["routes"]["other"]["exclusive_seconds"], 0)

    def test_bounds(self):
        start = timestamp("2026-01-01T09:00:02+09:00")
        end = timestamp("2026-01-01T00:00:03.000000001Z")
        rows = [row("a", "/api/inbox/events", 0, 2), row("a", "/api/announcements/events", 1, 2),
                row("a", "/api/restrictions/events", 3, 2), row("a", "/ws", 2, 0),
                row("a", "/ws", 4, 2), row("b", "/api/notifications", 1, "1.000000001")]
        report = measure(rows, start, end)
        self.assertEqual((report["requests"], report["outside"]), (4, 2))
        self.assertEqual(report["instance_seconds"], 1.000000002)
        self.assertEqual(report["routes"]["streams"]["instance_seconds"], 1.000000001)
        self.assertEqual(report["routes"]["game"]["request_seconds"], 0)

    def test_against_independent_seconds(self):
        rng = random.Random(724)
        for _ in range(50):
            rows, active = [], {}
            for _ in range(120):
                node, key = rng.choice("abc"), rng.choice(("game", "other"))
                at, duration = rng.randrange(60), rng.randrange(25)
                rows.append(row(node, "/ws" if key == "game" else "/asset", at, duration))
                for second in range(at, at + duration):
                    active.setdefault((node, second), set()).add(key)
            report = measure(rows)
            self.assertEqual(report["instance_seconds"], len(active))
            for key, metrics in report["routes"].items():
                self.assertEqual(metrics["instance_seconds"], sum(key in routes for routes in active.values()))
                self.assertEqual(metrics["exclusive_seconds"], sum(routes == {key} for routes in active.values()))

    def test_private_input(self):
        def run(data, status, *args):
            result = subprocess.run([sys.executable, str(TOOLS / "request_windows.py"), *args],
                                    text=True, input=data, capture_output=True)
            self.assertEqual(result.returncode, status)
            self.assertNotIn("PRIVATE", result.stdout + result.stderr)
            return json.loads(result.stdout) if result.stdout else None

        entry = row("PRIVATE", "/PRIVATE?query=PRIVATE", 0, 2)
        array = run(json.dumps([entry], indent=2), 0)
        self.assertEqual(array, run("\n" + json.dumps(entry) + "\n", 0))
        missing = {"timestamp": "PRIVATE"}
        invalid = row("a", "/ws", 0, -1)
        self.assertEqual(run(json.dumps([missing, invalid, entry]), 1)["skipped"], 2)
        self.assertEqual(run("[]", 1)["requests"], 0)
        run("PRIVATE", 2)
        run("[]", 2, "--start", entry["timestamp"])
        run("[]", 2, "--start", entry["timestamp"], "--end", entry["timestamp"])


if __name__ == "__main__":
    unittest.main()
