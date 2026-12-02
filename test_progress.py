"""Offline real subprocess streaming tests; no game/network access."""
import io
import json
import tempfile
from contextlib import redirect_stdout
from pathlib import Path
import unittest
from unittest.mock import patch

import update
import gui_bridge

EVENT = dict(type="progress", phase="download", completed=1, total=2, unit="bytes", speed_bps=1024.0, reused_bytes=0)

class ProgressTests(unittest.TestCase):
    def test_progress_validation_does_not_forward_technical_lines(self):
        self.assertEqual(update.progress_event(json.dumps(EVENT)), EVENT)
        for event in ["Error: failed", "[]", json.dumps(dict(EVENT, completed=True)),
                      json.dumps(dict(EVENT, completed=3)), json.dumps(dict(EVENT, phase="secret")),
                      json.dumps(dict(EVENT, total=-1))]:
            self.assertIsNone(update.progress_event(event))

    def test_speed_and_cache_fields_are_validated(self):
        for extra in [dict(speed_bps=-1), dict(speed_bps=float("nan")),
                      dict(speed_bps=float("inf")), dict(speed_bps=True),
                      dict(reused_bytes=2), dict(reused_bytes=-1)]:
            with self.subTest(extra=extra):
                self.assertIsNone(update.progress_event(json.dumps(dict(EVENT, **extra))))

    def test_real_subprocess_delivers_progress_before_process_exits(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            marker = root / "received"
            script = root / "hoyo"
            script.write_text('#!/usr/bin/env python3\nimport json,sys,time,os\n'
                'from pathlib import Path\n'
                'assert os.environ["HOYODOWN_PROGRESS"] == "1"\n'
                'print(' + repr(json.dumps(EVENT)) + ',flush=True)\n'
                'marker=Path(' + repr(str(marker)) + ')\n'
                'deadline=time.monotonic()+3\n'
                'while not marker.exists() and time.monotonic()<deadline: time.sleep(.01)\n'
                'assert marker.exists(), "progress buffered until exit"\n'
                'print("done",flush=True)\n')
            script.chmod(0o700)
            seen = []
            def on_progress(event):
                seen.append(event)
                marker.touch()
            token = update.PROGRESS_CALLBACK.set(on_progress)
            try:
                with patch.object(update, "BIN", script), patch.object(update, "log"):
                    self.assertEqual(update.run_hoyo(["sophon"]), "done\n")
            finally:
                update.PROGRESS_CALLBACK.reset(token)
            self.assertEqual(seen, [EVENT])

    def test_bridge_progress_stays_on_json_stdout_during_redirection(self):
        game = dict(code="nap", name="Test", config="unused", dir="unused")
        def process(game, args):
            print("technical detail")
            callback = update.PROGRESS_CALLBACK.get()
            assert callback is not None
            callback(EVENT)
            return "done"
        original = update.PROGRESS_CALLBACK.get()
        with patch.object(update, "GAMES", [game]), patch.object(update, "process_game", side_effect=process),              redirect_stdout(io.StringIO()) as stdout:
            self.assertEqual(gui_bridge.main(["apply", "nap"]), 0)
            events = [json.loads(line) for line in stdout.getvalue().splitlines()]
        self.assertIn(EVENT, events)
        self.assertEqual(events[-1]["type"], "result")
        self.assertIs(update.PROGRESS_CALLBACK.get(), original)

    def test_cache_verification_timeout_does_not_extend_normal_queries(self):
        import subprocess
        for args, expected in [(["sophon", "--dry-run", "--cache-status"], 600), (["game", "--json"], 30)]:
            with self.subTest(args=args), patch.object(update.subprocess, "run",
                    return_value=subprocess.CompletedProcess(args, 0, stdout="ok", stderr="")) as run, \
                    patch.object(update, "log"):
                self.assertEqual(update.run_hoyo(args), "ok")
                self.assertEqual(run.call_args.kwargs["timeout"], expected)

    def test_bridge_restores_callback_after_failure(self):
        original = update.PROGRESS_CALLBACK.get()
        with patch.object(update, "GAMES", [dict(code="nap")]),              patch.object(update, "process_game", side_effect=RuntimeError("failed")),              patch.object(update, "log"), redirect_stdout(io.StringIO()):
            self.assertEqual(gui_bridge.main(["apply", "nap"]), 1)
        self.assertIs(update.PROGRESS_CALLBACK.get(), original)

class DownloadTimeoutTests(unittest.TestCase):
    def test_writes_are_never_killed_by_a_fixed_timeout(self):
        import subprocess
        cases = [(["sophon", "update", "gid", "game", "1.0", "2.0", "/games/x"], None),
                 (["sophon", "full", "gid", "game", "2.0", "/tmp/full"], None),
                 (["sophon", "update", "gid", "game", "1.0", "2.0", "/games/x", "--cache-only"], None),
                 (["install", "fetch", "--json"], None),
                 (["sophon", "update", "gid", "game", "1.0", "2.0", "/games/x", "--dry-run"], 120),
                 (["game", "nap", "--json"], 30)]
        for args, expected in cases:
            with self.subTest(args=args), patch.object(
                    update.subprocess, "run",
                    return_value=subprocess.CompletedProcess(args, 0, stdout="ok", stderr="")) as run, \
                    patch.object(update, "log"):
                update.run_hoyo(args)
                self.assertEqual(run.call_args.kwargs["timeout"], expected)


if __name__ == "__main__":
    unittest.main()
