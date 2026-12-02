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


class FullPublicationTests(unittest.TestCase):
    def test_full_update_rejects_destination_symlinks_without_marking_version(self):
        for kind in ('directory', 'file'):
            with self.subTest(kind=kind), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                game_dir, outside = root / 'game', root / 'outside'
                game_dir.mkdir()
                outside.mkdir()
                cfg = game_dir / 'config.ini'
                original = '[General]\ngame_version=3.2.0\n'
                cfg.write_text(original)
                external = outside / 'a.bin'
                external.write_bytes(b'keep')
                if kind == 'directory':
                    (game_dir / 'data').symlink_to(outside, target_is_directory=True)
                else:
                    (game_dir / 'data').mkdir()
                    (game_dir / 'data' / 'a.bin').symlink_to(external)
                full = root / 'full'
                source = full / 'nap-3.3.0-full'
                (source / 'data').mkdir(parents=True)
                (source / 'data' / 'a.bin').write_bytes(b'new')
                game = dict(code='nap', name='Test', config=str(cfg), dir=str(game_dir))
                args = argparse.Namespace(full=True, threads=4, silent=True, dry_run=False)
                with patch.object(update, 'FULL', full), patch.object(update, 'game_id', return_value='fixture'), \
                     patch.object(update, 'version_list', return_value=VERSIONS), patch.object(update, 'run_hoyo'), \
                     patch.object(update, 'set_config_version') as write_version, patch.object(update, 'cleanup_downloads') as cleanup:
                    with self.assertRaises((OSError, RuntimeError)):
                        update.process_game(game, args)
                    write_version.assert_not_called()
                    cleanup.assert_not_called()
                self.assertEqual(external.read_bytes(), b'keep')
                self.assertEqual(cfg.read_text(), original)
                self.assertTrue(source.exists())

    def test_full_publication_copies_nested_files_and_retains_executable_mode(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            src, dst = root / 'src', root / 'dst'
            (src / 'data').mkdir(parents=True)
            dst.mkdir()
            (src / 'data' / 'a.bin').write_bytes(b'new')
            (src / 'game.exe').write_bytes(b'program')
            (src / 'game.exe').chmod(0o755)
            (dst / 'unrelated').write_bytes(b'keep')
            update.publish_full_tree(src, dst)
            self.assertEqual((dst / 'data' / 'a.bin').read_bytes(), b'new')
            self.assertEqual((dst / 'game.exe').stat().st_mode & 0o777, 0o755)
            self.assertEqual((dst / 'unrelated').read_bytes(), b'keep')
            self.assertEqual(list(dst.rglob('.hoyo-update-*')), [])


if __name__ == "__main__":
    unittest.main()
