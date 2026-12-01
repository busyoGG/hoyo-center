"""Offline tests for the JSON Lines GUI bridge."""
import argparse
import io
import json
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
import unittest
from unittest.mock import patch

import gui_bridge


class GuiBridgeTests(unittest.TestCase):
    def setUp(self):
        self.game = {"code": "test", "name": "Test Game",
                     "dir": "/not-a-real-game", "config": "/not-a-real-config.ini"}
        self.original_process = gui_bridge.update.process_game
        self.patches = [
            patch.object(gui_bridge.update, "GAMES", [self.game]),
            patch.object(gui_bridge.update, "CFG", {"threads": "8"}),
            patch.object(gui_bridge.update, "GAME_IDS", {"secret-id"}),
            patch.object(gui_bridge.update, "installed_version", return_value="1.2.3"),
            patch.object(gui_bridge.update, "process_game", return_value="Check complete"),
            patch.object(gui_bridge.update, "run_hoyo", side_effect=AssertionError("No network allowed")),
        ]
        mocks = [p.start() for p in self.patches]
        for p in self.patches:
            self.addCleanup(p.stop)
        self.version, self.process, self.hoyo = mocks[3:]

    def invoke(self, argv):
        stdout, stderr = io.StringIO(), io.StringIO()
        with redirect_stdout(stdout), redirect_stderr(stderr):
            code = gui_bridge.main(argv)
        lines = stdout.getvalue().splitlines()
        self.assertTrue(lines)
        events = [json.loads(line) for line in lines]
        return code, events, stderr.getvalue()

    def test_list_reads_local_versions_only(self):
        code, events, _ = self.invoke(["list"])
        self.assertEqual(code, 0)
        self.assertEqual(events, [{"type": "games", "games": [
            dict(self.game, version="1.2.3", error=None, install_support=gui_bridge.first_install.install_support(self.game["code"]))], "threads": 8}])
        self.version.assert_called_once_with(Path(self.game["config"]))
        self.process.assert_not_called()
        self.hoyo.assert_not_called()

    def test_list_isolates_and_redacts_each_version_error(self):
        other = dict(self.game, code="other")
        with patch.object(gui_bridge.update, "GAMES", [self.game, other]):
            self.version.side_effect = [OSError("missing secret-id"), "2.0"]
            code, events, _ = self.invoke(["list"])
        self.assertEqual(code, 0)
        games = events[0]["games"]
        self.assertIsNone(games[0]["version"])
        self.assertEqual(games[0]["error"], "missing <id>")
        self.assertEqual(games[1]["version"], "2.0")
        self.assertIsNone(games[1]["error"])
        self.hoyo.assert_not_called()

    def test_uninstalled_game_lists_without_reading_version(self):
        game = dict(code="hyg", name="星布谷地", dir=None, config=None)
        with patch.object(gui_bridge.update, "GAMES", [game]):
            code, events, _ = self.invoke(["list"])
        self.assertEqual(code, 0)
        self.assertIsNone(events[0]["games"][0]["version"])
        self.assertIn("未安装", events[0]["games"][0]["error"])
        self.version.assert_not_called()
        self.hoyo.assert_not_called()

    def test_uninstalled_game_rejects_update_before_handlers(self):
        for missing in (None, "", "   "):
            game = dict(code="hyg", name="星布谷地", dir=missing, config=missing)
            for action in ("check", "apply"):
                with self.subTest(action=action, missing=missing), patch.object(gui_bridge.update, "GAMES", [game]):
                    code, events, _ = self.invoke([action, "hyg"])
                self.assertEqual(code, 1)
                self.assertFalse(events[-1]["ok"])
                self.assertIn("未安装", events[-1]["user_message"])
        self.version.assert_not_called()
        self.process.assert_not_called()
        self.hoyo.assert_not_called()

    def test_cli_handlers_skip_unconfigured_paths(self):
        game = dict(code="hyg", name="星布谷地", dir=None, config=None)
        with patch.object(gui_bridge.update, "version_list") as versions:
            self.assertIn("未安装", self.original_process(game, argparse.Namespace()))
            self.assertFalse(versions.called)
            versions.return_value = []
            with self.assertRaisesRegex(RuntimeError, "官方暂未提供"):
                gui_bridge.update.predownload_game(game, argparse.Namespace())
            versions.assert_called_once_with("hyg")

    def test_empty_list_and_default_threads(self):
        with patch.object(gui_bridge.update, "GAMES", []), patch.object(gui_bridge.update, "CFG", {}):
            code, events, _ = self.invoke(["list"])
        self.assertEqual(code, 0)
        self.assertEqual(events, [{"type": "games", "games": [], "threads": 4}])

    def test_check_and_apply_pass_exact_options(self):
        for action in ("check", "apply"):
            with self.subTest(action=action):
                self.process.reset_mock()
                code, events, _ = self.invoke([action, "test"])
                self.assertEqual(code, 0)
                self.assertEqual([event["type"] for event in events], ["status", "result"])
                self.assertEqual(events[-1], {"type": "result", "ok": True, "message": "Check complete",
                    "user_message": "更新准备已完成，请确认是否下载并安装。" if action == "check" else "游戏更新完成，可以开始游玩了。"})
                game, args = self.process.call_args.args
                self.assertIs(game, self.game)
                self.assertEqual(vars(args), {"full": False, "threads": 8,
                                             "silent": True, "dry_run": action == "check"})
                self.process.assert_called_once()

    def test_action_defaults_threads(self):
        with patch.object(gui_bridge.update, "CFG", {}):
            code, _, _ = self.invoke(["check", "test"])
        self.assertEqual(code, 0)
        self.assertEqual(self.process.call_args.args[1].threads, 4)

    def test_unknown_and_duplicate_codes_fail_without_processing(self):
        for games in ([], [self.game, self.game]):
            with self.subTest(count=len(games)), patch.object(gui_bridge.update, "GAMES", games):
                code, events, _ = self.invoke(["apply", "test"])
                self.assertNotEqual(code, 0)
                self.assertFalse(events[-1]["ok"])
                self.assertIn("exactly one", events[-1]["message"])
        self.process.assert_not_called()

    def test_missing_paths_and_unavailable_versions_are_not_success(self):
        for reason in (gui_bridge.MISSING_PATHS, gui_bridge.NO_VERSIONS):
            with self.subTest(reason=reason):
                self.process.return_value = f"Test Game: {reason}"
                code, events, _ = self.invoke(["apply", "test"])
                self.assertNotEqual(code, 0)
                self.assertFalse(events[-1]["ok"])
                self.assertEqual(events[-1]["message"], self.process.return_value)

    def test_exceptions_produce_redacted_failure(self):
        self.process.side_effect = RuntimeError("failed secret-id")
        code, events, _ = self.invoke(["apply", "test"])
        self.assertEqual(code, 1)
        self.assertEqual(events[-1], {"type": "result", "ok": False, "message": "failed <id>",
            "user_message": gui_bridge.friendly_error("failed <id>")})

    def test_process_prints_do_not_pollute_stdout_and_result_is_redacted(self):
        def noisy_process(game, args):
            print("non-JSON diagnostic")
            return "done secret-id"
        self.process.side_effect = noisy_process
        code, events, stderr = self.invoke(["check", "test"])
        self.assertEqual(code, 0)
        self.assertIn("non-JSON diagnostic", stderr)
        self.assertEqual(events[-1]["message"], "done <id>")

    def test_invalid_commands_emit_json_failure(self):
        for argv in ([], ["list", "extra"], ["apply"], ["check", "test", "extra"], ["delete", "test"]):
            with self.subTest(argv=argv):
                code, events, _ = self.invoke(argv)
                self.assertEqual(code, 1)
                self.assertEqual(len(events), 1)
                self.assertFalse(events[0]["ok"])
                self.assertIn("Usage:", events[0]["message"])
        self.process.assert_not_called()


class PredownloadCacheTests(unittest.TestCase):
    def test_status_uses_readonly_cache_command(self):
        game = {"code": "test", "dir": "/fake-game"}
        with patch.object(gui_bridge.update, "game_id", return_value="id"), \
             patch.object(gui_bridge.update, "run_hoyo", return_value='{"type":"cache_status","complete":true}') as run:
            self.assertTrue(gui_bridge.predownload_cached(game, "1.2.3", "1.3.0"))
            args = run.call_args.args[0]
            self.assertIn("--cache-status", args)
            self.assertIn("--dry-run", args)
            self.assertIn("predownload", args)
            self.assertIn("1.3.0", args)
        for reply, expected in [('{"type":"cache_status","complete":false}', False), ('{}', None), ('bad JSON', None)]:
            with patch.object(gui_bridge.update, "game_id", return_value="id"), \
                 patch.object(gui_bridge.update, "run_hoyo", return_value=reply):
                self.assertIs(gui_bridge.predownload_cached(game, "1.2.3", "1.3.0"), expected)


if __name__ == "__main__":
    unittest.main()
