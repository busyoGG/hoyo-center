"""Offline regression tests for released-build selection."""
import argparse
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import update


VERSIONS = [
    {"version": "3.4.0", "protocol": "sophon", "branch": "predownload", "update_from": ["3.3.0", "3.2.0"]},
    {"version": "3.3.0", "protocol": "sophon", "branch": "main", "update_from": ["3.2.0", "3.1.0"]},
    {"version": "3.3.0", "protocol": "http-archive", "branch": "main"},
]


class ReleasedBuildTests(unittest.TestCase):
    def test_only_released_sophon_builds_are_selected(self):
        self.assertEqual(update.sophon_versions(VERSIONS), [VERSIONS[1]])

    def test_current_release_is_up_to_date_despite_predownload(self):
        self.assertEqual(update.steps("3.3.0", VERSIONS), [])

    def test_older_install_targets_release(self):
        self.assertEqual(update.steps("3.2.0", VERSIONS), [("3.2.0", "3.3.0")])

    def test_unlisted_old_tag_still_targets_release(self):
        self.assertEqual(update.steps("3.0.0", VERSIONS), [("3.0.0", "3.3.0")])

    def test_predownload_or_unidentified_branch_is_not_a_release(self):
        self.assertIsNone(update.steps("3.2.0", [VERSIONS[0]]))
        self.assertIsNone(update.steps("3.2.0", [{"protocol": "sophon", "version": "3.4.0"}]))

    def test_process_current_release_never_downloads_or_changes_config(self):
        with tempfile.TemporaryDirectory() as directory:
            cfg = Path(directory) / "config.ini"
            original = "[General]\ngame_version=3.3.0\n"
            cfg.write_text(original)
            game = {"code": "nap", "name": "绝区零", "config": str(cfg), "dir": directory}
            args = argparse.Namespace(full=False, threads=4, silent=True, dry_run=True)
            with patch.object(update, "game_id", return_value="test-id"),                  patch.object(update, "version_list", return_value=VERSIONS),                  patch.object(update, "run_hoyo") as run,                  patch.object(update, "set_config_version") as write:
                self.assertEqual(update.process_game(game, args), "绝区零: 已是最新 3.3.0")
                run.assert_not_called()
                write.assert_not_called()
            self.assertEqual(cfg.read_text(), original)


if __name__ == "__main__":
    unittest.main()
