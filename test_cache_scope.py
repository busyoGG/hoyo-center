"""Offline tests for game/version cache isolation and scoped cleanup."""
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import update


class CacheScopeTests(unittest.TestCase):
    def test_alias_and_explicit_game_id_use_same_scope(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(update, "SPOOL", Path(tmp) / "chunks"), patch.object(update, "UPDATE_TEMP", Path(tmp) / "scratch"):
            expected = str(update.cache_scope("nap", "3.4.0"))
            for gid, code in [("nap", None), ("official-id", "nap")]:
                args = update.sophon_cmd("update", gid, "3.3.0", "3.4.0", Path(tmp), 1, True, True)
                env = update.cache_environment(args, code)
                self.assertEqual(env["HOYODOWN_SPOOL_DIR"], expected)
                self.assertEqual(env["HOYODOWN_LEGACY_SPOOL_DIR"], str(update.SPOOL))
                self.assertEqual(env["HOYODOWN_CACHE_GAME"], "nap")
                self.assertEqual(env["HOYODOWN_CACHE_FROM"], "3.3.0")
                self.assertFalse(Path(expected).exists())

    def test_scopes_do_not_overlap_games_versions_or_regions(self):
        a = update.cache_scope("nap", "3.4.0")
        self.assertNotEqual(a, update.cache_scope("hk4e", "3.4.0"))
        self.assertNotEqual(a, update.cache_scope("nap", "3.5.0"))
        with patch.object(update, "SOPHON_REGION", "OSREL"):
            self.assertNotEqual(a, update.cache_scope("nap", "3.4.0"))

    def test_unsafe_scope_rejected_before_writing(self):
        for code, version in [("../nap", "3.4.0"), ("nap", "../../other"), ("nap", ".."), ("", "3.4.0")]:
            with self.subTest(code=code, version=version), self.assertRaises(ValueError):
                update.cache_scope(code, version)

    def test_cleanup_keeps_other_games_future_versions_and_legacy(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(update, "SPOOL", Path(tmp) / "chunks"), patch.object(update, "UPDATE_TEMP", Path(tmp) / "scratch"):
            target = update.cache_scope("nap", "3.3.0")
            others = [update.cache_scope("nap", "3.4.0"), update.cache_scope("hk4e", "7.3.0"), update.SPOOL]
            for d in [target, *others]:
                d.mkdir(parents=True, exist_ok=True)
                (d / "keep.chunk").write_bytes(b"cache")
            update.cleanup_downloads(code="nap", versions=["3.3.0"])
            self.assertFalse((target / "keep.chunk").exists())
            for d in others:
                self.assertEqual((d / "keep.chunk").read_bytes(), b"cache")
            update.cleanup_downloads()  # No scope must never mean clear everything.
            self.assertTrue((update.SPOOL / "keep.chunk").exists())

    def test_full_download_uses_requested_scope(self):
        with tempfile.TemporaryDirectory() as tmp:
            args = update.sophon_cmd("full", "official-id", "", "7.2.0", Path(tmp), 1, True, True)
            env = update.cache_environment(args, "hk4e")
            self.assertEqual(env["HOYODOWN_SPOOL_DIR"], str(update.cache_scope("hk4e", "7.2.0")))


if __name__ == "__main__":
    unittest.main()
