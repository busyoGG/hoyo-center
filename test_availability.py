"""User-facing download availability, separate from technical output."""
import unittest
from unittest.mock import patch
import gui_bridge

class AvailabilityTests(unittest.TestCase):
    def status(self, current="3.3.0", released: str | None="3.3.0", pre: str | None="3.4.0", supported=True):
        versions: list[dict] = [dict(protocol="sophon", branch="main", version=released)] if released else []
        if pre:
            versions.append(dict(protocol="sophon", branch="predownload", version=pre, update_from=[current] if supported else []))
        with patch.object(gui_bridge.update, "installed_version", return_value=current),              patch.object(gui_bridge.update, "version_list", return_value=versions),              patch("gui_bridge.Path.is_dir", return_value=True), patch.object(gui_bridge, "predownload_cached", return_value=getattr(self, "cached", False)):
            return gui_bridge.availability(dict(code="nap", config="unused", dir="unused"))

    def test_latest_release_can_still_predownload(self):
        event = self.status()
        self.assertFalse(event["release"]["available"])
        self.assertEqual(event["release"]["title"], "已下载 · 已是最新")
        self.assertTrue(event["predownload"]["available"])
        self.assertEqual(event["predownload"]["version"], "3.4.0")

    def test_older_install_can_update_but_must_wait_for_predownload(self):
        event = self.status(current="3.2.0", supported=False)
        self.assertTrue(event["release"]["available"])
        self.assertFalse(event["predownload"]["available"])
        self.assertEqual(event["predownload"]["title"], "请先更新游戏")

    def test_no_predownload_is_not_a_network_error(self):
        event = self.status(pre=None)
        self.assertFalse(event["predownload"]["available"])
        self.assertEqual(event["predownload"]["title"], "暂未开放")

    def test_newer_local_version_is_not_offered_a_downgrade(self):
        event = self.status(current="3.5.0")
        self.assertFalse(event["release"]["available"])
        self.assertFalse(event["predownload"]["available"])

    def test_stream_releases_catalog_before_cache_check(self):
        import io
        import json
        from contextlib import redirect_stdout
        pending = dict(type="availability",
            release=dict(available=False, version="3.3.0", title="已下载", reason="ok"),
            predownload=dict(available=True, version="3.4.0", title="可预下载", reason="ok"))
        output = io.StringIO()
        def check(*args):
            first = json.loads(output.getvalue().splitlines()[0])
            self.assertEqual(first["release"]["version"], "3.3.0")
            self.assertTrue(first["cache_pending"])
            self.assertFalse(first["predownload"]["available"])
            return True
        with patch.object(gui_bridge, "availability", return_value=pending), \
             patch.object(gui_bridge.update, "installed_version", return_value="3.3.0"), \
             patch.object(gui_bridge, "predownload_cached", side_effect=check), redirect_stdout(output):
            gui_bridge.stream_availability(dict(code="nap", config="unused"))
        final = json.loads(output.getvalue().splitlines()[-1])
        self.assertEqual(final["predownload"]["title"], "已下载")

    def test_unknown_cache_is_not_reported_missing(self):
        import io
        import json
        from contextlib import redirect_stdout
        pending = dict(type="availability", release={},
            predownload=dict(available=True, version="3.4.0", title="可预下载", reason="ok"))
        with patch.object(gui_bridge, "availability", return_value=pending), \
             patch.object(gui_bridge.update, "installed_version", return_value="3.3.0"), \
             patch.object(gui_bridge, "predownload_cached", return_value=None), redirect_stdout(io.StringIO()) as output:
            gui_bridge.stream_availability(dict(code="nap", config="unused"))
        final = json.loads(output.getvalue().splitlines()[-1])
        self.assertIn("缓存待确认", final["predownload"]["title"])
        self.assertTrue(final["predownload"]["available"])

    def test_missing_release_is_explicit(self):
        self.assertEqual(self.status(released=None)["release"]["title"], "暂无可用版本")

    def test_missing_install_does_not_enable_download(self):
        with patch.object(gui_bridge.update, "installed_version", return_value="3.3.0"),              patch("gui_bridge.Path.is_dir", return_value=False):
            with self.assertRaisesRegex(RuntimeError, "找不到安装目录"):
                gui_bridge.availability(dict(code="nap", config="unused", dir="unused"))

    def test_complete_cache_disables_download_and_survives_refresh(self):
        self.cached = True
        for _ in range(2):
            pre = self.status()["predownload"]
            self.assertEqual(pre["title"], "已下载")
            self.assertFalse(pre["available"])
        self.cached = False
        self.assertEqual(self.status()["predownload"]["title"], "可预下载")

    def test_technical_errors_are_not_shown_to_user(self):
        message = gui_bridge.friendly_error("Error: getBuild failed: not found (-202)")
        self.assertNotIn("getBuild", message)
        self.assertNotIn("-202", message)
        self.assertIn("重试", message)

if __name__ == "__main__":
    unittest.main()
