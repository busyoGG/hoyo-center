"""Offline pre-download safety and bridge regression tests."""
import argparse
import io
import json
from contextlib import redirect_stdout
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import update
import gui_bridge


class PredownloadTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.cfg = self.root / "config.ini"
        self.cfg.write_text("[General]\ngame_version=3.3.0\n")
        self.game = dict(code="nap", name="绝区零", dir=str(self.root), config=str(self.cfg))
        self.versions: list[dict] = [dict(protocol="sophon", branch="predownload", version="3.4.0", update_from=["3.3.0"])]
        self.args = argparse.Namespace(threads=4, silent=True, dry_run=True)

    def invoke(self):
        with patch.object(update, "version_list", return_value=self.versions),              patch.object(update, "game_id", return_value="test-id"),              patch.object(update, "run_hoyo", return_value="cached chunks") as run,              patch.object(update, "set_config_version") as write,              patch.object(update, "cleanup_downloads") as cleanup:
            result = update.predownload_game(self.game, self.args)
            write.assert_not_called()
            cleanup.assert_not_called()
            self.assertEqual(self.cfg.read_text(), "[General]\ngame_version=3.3.0\n")
            return result, run.call_args

    def test_precheck_has_correct_branch_cache_flag_and_no_writes(self):
        result, call = self.invoke()
        cmd = call.args[0]
        self.assertEqual(cmd[:6], ["sophon", "update", "test-id", "game", "3.3.0", "3.4.0"])
        self.assertEqual(cmd[-3:], ["--branch", "predownload", "--cache-only"])
        self.assertIn("--dry-run", cmd)
        self.assertIn("预检通过", result)
        self.assertIsNone(call.kwargs["stdin_data"])

    def test_actual_download_keeps_cache_and_version(self):
        self.args.dry_run = False
        result, call = self.invoke()
        self.assertNotIn("--dry-run", call.args[0])
        self.assertIn("预下载完成", result)
        self.assertIn(str(update.SPOOL), result)

    def test_no_predownload_does_not_fall_back_to_release(self):
        self.versions = [dict(protocol="sophon", branch="main", version="3.3.0")]
        with self.assertRaisesRegex(RuntimeError, "暂未开放"):
            self.invoke()

    def test_unsupported_old_version_does_not_full_download(self):
        self.versions[0]["update_from"] = ["3.2.0"]
        with self.assertRaisesRegex(RuntimeError, "请先更新正式版"):
            self.invoke()

    def test_already_installed_target_is_rejected(self):
        self.versions[0]["version"] = "3.3.0"
        with self.assertRaisesRegex(RuntimeError, "无需预下载"):
            self.invoke()

    def test_backend_errors_propagate_without_success(self):
        with patch.object(update, "version_list", return_value=self.versions),              patch.object(update, "game_id", return_value="test-id"),              patch.object(update, "run_hoyo", side_effect=RuntimeError("network failed")):
            with self.assertRaisesRegex(RuntimeError, "network failed"):
                update.predownload_game(self.game, self.args)

    def test_bridge_routes_both_operations_without_normal_update(self):
        for action in ("precheck", "predownload"):
            with self.subTest(action=action),                  patch.object(update, "GAMES", [self.game]),                  patch.object(update, "predownload_game", return_value="预下载成功") as pre,                  patch.object(update, "process_game") as normal, redirect_stdout(io.StringIO()) as stdout:
                self.assertEqual(gui_bridge.main([action, "nap"]), 0)
                self.assertTrue(json.loads(stdout.getvalue().splitlines()[-1])["ok"])
                self.assertEqual(pre.call_args.args[1].dry_run, action == "precheck")
                normal.assert_not_called()

    def test_bridge_no_predownload_is_failure(self):
        with patch.object(update, "GAMES", [self.game]),              patch.object(update, "predownload_game", side_effect=RuntimeError("官方暂未开放预下载")),              redirect_stdout(io.StringIO()) as stdout:
            self.assertEqual(gui_bridge.main(["precheck", "nap"]), 1)
            self.assertFalse(json.loads(stdout.getvalue().splitlines()[-1])["ok"])


if __name__ == "__main__":
    unittest.main()
