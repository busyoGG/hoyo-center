"""Offline directory configuration tests; all writes stay in temporary directories."""
from __future__ import annotations

from contextlib import redirect_stderr, redirect_stdout
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import gui_bridge


class GamePathTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.install = self.root / "游戏 directory"
        self.install.mkdir()
        self.config = self.install / "config.ini"
        self.config.write_text("[General]\ngame_version=1.2.3\nchannel=keep\n", encoding="utf-8")
        self.games_file = self.root / "games.json"
        self.games = [
            {"code": "test", "name": "测试游戏", "dir": None, "config": None,
             "channel": "cn", "custom": {"nested": [1, "keep"]}},
            {"code": "other", "name": "Other", "dir": "/unchanged", "config": "/unchanged/config.ini",
             "extra": True},
        ]
        self.games_file.write_text(json.dumps(self.games, ensure_ascii=False), encoding="utf-8")
        self.original = self.games_file.read_bytes()
        self.config_original = self.config.read_bytes()
        for item in (
            patch.object(gui_bridge.update, "GAMES_FILE", self.games_file),
            patch.object(gui_bridge.update, "GAMES", [{"code": "stale", "name": "Stale"}]),
            patch.object(gui_bridge.update, "log"),
            patch.object(gui_bridge.update, "run_hoyo", side_effect=AssertionError("No downloads allowed")),
        ):
            item.start()
            self.addCleanup(item.stop)

    def assert_unchanged(self):
        self.assertEqual(self.games_file.read_bytes(), self.original)
        self.assertEqual(list(self.root.glob(".games.json.*.tmp")), [])

    def invoke(self, argv):
        stdout, stderr = io.StringIO(), io.StringIO()
        with redirect_stdout(stdout), redirect_stderr(stderr):
            result = gui_bridge.main(argv)
        return result, [json.loads(line) for line in stdout.getvalue().splitlines()]

    def test_saves_exact_directory_preserving_all_other_data(self):
        expected = [dict(game) for game in self.games]
        expected[0].update(dir=str(self.install), config=str(self.config))
        entry = gui_bridge.save_game_path("test", str(self.install))
        self.assertEqual(json.loads(self.games_file.read_text(encoding="utf-8")), expected)
        self.assertEqual(entry, {"code": "test", "name": "测试游戏", "dir": str(self.install),
                                 "config": str(self.config), "version": "1.2.3", "error": None, "install_support": gui_bridge.first_install.install_support("test")})
        self.assertEqual(self.config.read_bytes(), self.config_original)
        self.assertEqual(gui_bridge.update.GAMES, [{"code": "stale", "name": "Stale"}])

    def test_reads_latest_games_file_for_each_save(self):
        latest = self.games + [{"code": "added", "name": "Added", "custom": "new"}]
        latest[0]["latest_field"] = "preserved"
        self.games_file.write_text(json.dumps(latest), encoding="utf-8")
        gui_bridge.save_game_path("test", str(self.install))
        saved = json.loads(self.games_file.read_text(encoding="utf-8"))
        self.assertEqual(saved[0]["latest_field"], "preserved")
        self.assertEqual(saved[2], latest[2])

    def test_missing_invalid_and_parent_paths_do_not_write_or_search(self):
        for directory in ("", "   ", str(self.root / "missing"), str(self.config), str(self.root)):
            with self.subTest(directory=directory):
                with self.assertRaises(gui_bridge.GamePathError):
                    gui_bridge.save_game_path("test", directory)
                self.assert_unchanged()

    def test_missing_config_does_not_write(self):
        self.config.unlink()
        with self.assertRaisesRegex(gui_bridge.GamePathError, "config.ini"):
            gui_bridge.save_game_path("test", str(self.install))
        self.assert_unchanged()

    def test_invalid_missing_malformed_or_empty_versions_do_not_write(self):
        for text in ("", "not an ini file", "[Other]\ngame_version=1.2.3\n", "[General]\n",
                     "[General]\ngame_version=\n", "[General]\ngame_version=1\n",
                     "[General]\ngame_version=1.2-beta\n", "[General]\ngame_version=1..2\n",
                     "[General]\ngame_version=1.2\ngame_version=2.3\n"):
            with self.subTest(text=text):
                self.config.write_text(text, encoding="utf-8")
                with self.assertRaises(gui_bridge.GamePathError):
                    gui_bridge.save_game_path("test", str(self.install))
                self.assert_unchanged()
                self.assertEqual(self.config.read_text(encoding="utf-8"), text)

    def test_unknown_duplicate_and_malformed_catalog_do_not_write(self):
        for games in ([], self.games + [self.games[0]], {}, ["invalid"]):
            with self.subTest(games=games):
                self.games_file.write_text(json.dumps(games), encoding="utf-8")
                self.original = self.games_file.read_bytes()
                with self.assertRaises(gui_bridge.GamePathError):
                    gui_bridge.save_game_path("test", str(self.install))
                self.assert_unchanged()

    def test_replace_is_same_directory_and_failure_cleans_temporary(self):
        def fail_replace(source, destination):
            self.assertEqual(Path(source).parent, self.games_file.parent)
            self.assertEqual(destination, self.games_file)
            self.assertTrue(Path(source).is_file())
            self.assertEqual(self.games_file.read_bytes(), self.original)
            raise OSError("simulated replace failure")
        with patch.object(gui_bridge.os, "replace", side_effect=fail_replace) as replace:
            with self.assertRaisesRegex(gui_bridge.GamePathError, "无法保存"):
                gui_bridge.save_game_path("test", str(self.install))
        replace.assert_called_once()
        self.assert_unchanged()

    def test_write_failure_cleans_temporary_without_changing_catalog(self):
        with patch.object(gui_bridge.json, "dump", side_effect=OSError("disk full")):
            with self.assertRaises(gui_bridge.GamePathError):
                gui_bridge.save_game_path("test", str(self.install))
        self.assert_unchanged()

    def test_success_calls_atomic_replace_and_emits_configured_json(self):
        with patch.object(gui_bridge.os, "replace", wraps=os.replace) as replace:
            result, events = self.invoke(["set-path", "test", str(self.install)])
        replace.assert_called_once()
        self.assertEqual(result, 0)
        self.assertEqual(len(events), 1)
        self.assertEqual(events[0]["type"], "configured")
        self.assertTrue(events[0]["user_message"])
        self.assertEqual(events[0]["games"], [{"code": "test", "name": "测试游戏",
                         "dir": str(self.install), "config": str(self.config), "version": "1.2.3", "error": None, "install_support": gui_bridge.first_install.install_support("test")}])

    def test_invalid_command_path_emits_friendly_failure_without_writes(self):
        for argv in (["set-path", "test", str(self.root)], ["set-path"], ["set-path", "test"]):
            with self.subTest(argv=argv):
                result, events = self.invoke(argv)
                self.assertEqual(result, 1)
                self.assertEqual(len(events), 1)
                self.assertEqual(events[0]["type"], "result")
                self.assertFalse(events[0]["ok"])
                self.assertIn("config.ini", events[0]["user_message"])
                self.assert_unchanged()


if __name__ == "__main__":
    unittest.main()
