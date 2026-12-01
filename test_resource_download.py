"""Generic resource-only download tests: no live requests or game writes."""
import argparse
from contextlib import redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import first_install
import gui_bridge
import first_install
import update

STABLE = dict(protocol="sophon", branch="main", version="1.0.0")
PRE = dict(protocol="sophon", branch="predownload", version="1.1.0", update_from=["1.0.0"])


class ResourceDownloadTests(unittest.TestCase):
    def setUp(self):
        self.game = dict(code="hyg", name="星布谷地", dir=None, config=None)

    def test_all_games_without_install_use_full_cache(self):
        for code in ["hyg", "hk4e", "hkrpg", "nap", "bh3"]:
            for versions, branch, target in [([STABLE], "main", "1.0.0"), ([STABLE, PRE], "predownload", "1.1.0")]:
                with self.subTest(code=code, branch=branch):
                    game = dict(self.game, code=code)
                    plan = update.resource_plan(game, versions)
                    self.assertEqual(plan["mode"], "full")
                    self.assertEqual(plan["branch"], branch)
                    self.assertEqual(plan["version"], target)
                    cmd = update.resource_command(game, plan, 1, True, True)
                    self.assertEqual(cmd[:5], ["sophon", "full", code, "all", target])
                    self.assertIn("--cache-only", cmd)
                    self.assertIn("--dry-run", cmd)
                    env = update.cache_environment(cmd, code)
                    self.assertEqual(env["HOYODOWN_SPOOL_DIR"], str(update.cache_scope(code, target) / "full"))

    def test_full_predownload_does_not_invoke_install_or_register(self):
        for dry in [True, False]:
            args = argparse.Namespace(threads=1, silent=True, dry_run=dry)
            with patch.object(update, "version_list", return_value=[STABLE]), patch.object(update, "run_hoyo", return_value="cached") as run, patch.object(update, "set_config_version") as version, patch.object(first_install, "run_content") as install:
                result = update.predownload_game(self.game, args)
                self.assertIn("整包预下载", result)
                self.assertIn("不安装", result)
                self.assertEqual("--dry-run" in run.call_args.args[0], dry)
                version.assert_not_called()
                install.assert_not_called()

    def test_availability_uninstalled_has_resource_but_no_update(self):
        with patch.object(update, "version_list", return_value=[STABLE]), patch.object(gui_bridge, "predownload_cached", return_value=False):
            status = gui_bridge.availability(self.game)
        self.assertFalse(status["release"]["available"])
        self.assertTrue(status["predownload"]["available"])
        self.assertEqual(status["predownload"]["title"], "可整包预下载")
        self.assertIn("当前正式版", status["predownload"]["reason"])
        self.assertIn("非下一版本预下载", status["predownload"]["reason"])

    def test_unsupported_install_warning_survives_every_cache_status(self):
        for cached in (True, False, None):
            output = io.StringIO()
            with self.subTest(cached=cached), patch.object(update, "version_list", return_value=[STABLE]), patch.object(gui_bridge, "predownload_cached", return_value=cached), patch.object(first_install, "install_support", return_value=dict(available=False)), redirect_stdout(output):
                gui_bridge.stream_availability(self.game)
            events = [json.loads(line) for line in output.getvalue().splitlines()]
            for event in events:
                self.assertIn("下载完成也不会解锁安装", event["predownload"]["reason"])
                self.assertNotIn("AudioLangRecord", event["predownload"]["reason"])

    def test_unsupported_warning_is_shown_before_and_after_download(self):
        for action in ("precheck", "predownload"):
            with self.subTest(action=action), patch.object(update, "GAMES", [self.game]), patch.object(update, "predownload_game", return_value="完成"), patch.object(first_install, "install_support", return_value=dict(available=False)), redirect_stdout(io.StringIO()) as output:
                self.assertEqual(gui_bridge.main([action, "hyg"]), 0)
            result = json.loads(output.getvalue().splitlines()[-1])
            self.assertIn("本工具暂不能安装此游戏", result["user_message"])

    def test_hyg_install_capability_and_resource_state_agree(self):
        with patch.object(update, "REGION", "cn"), patch.object(update, "version_list", return_value=[STABLE]), patch.object(gui_bridge, "predownload_cached", return_value=True):
            self.assertTrue(first_install.install_support("hyg")["available"])
            result = gui_bridge.availability(self.game)
        self.assertIn("复用已校验缓存", result["predownload"]["reason"])
        self.assertNotIn("暂不能安装", result["predownload"]["reason"])
        with patch.object(update, "REGION", "global"):
            self.assertFalse(first_install.install_support("hyg")["available"])

    def test_supported_install_explains_reuse_instead_of_false_warning(self):
        game = dict(self.game, code="hk4e")
        with patch.object(update, "version_list", return_value=[STABLE]), patch.object(gui_bridge, "predownload_cached", return_value=True):
            result = gui_bridge.availability(game)
        self.assertIn("复用已校验缓存", result["predownload"]["reason"])
        self.assertNotIn("暂不能安装", result["predownload"]["reason"])

    def test_full_cache_status_uses_all_categories_and_completed_badge(self):
        with patch.object(update, "version_list", return_value=[PRE]), patch.object(update, "run_hoyo", return_value='{"type":"cache_status","complete":true}') as run:
            self.assertTrue(gui_bridge.predownload_cached(self.game, None, "1.1.0"))
            self.assertEqual(run.call_args.args[0][:5], ["sophon", "full", "hyg", "all", "1.1.0"])
            status = gui_bridge.availability(self.game)
            self.assertEqual(status["predownload"]["title"], "已下载")
            self.assertFalse(status["predownload"]["available"])

    def test_uninstalled_streams_catalog_before_resource_check(self):
        output = io.StringIO()
        def cached(*args):
            pending = [json.loads(line) for line in output.getvalue().splitlines()]
            self.assertTrue(pending[0]["cache_pending"])
            self.assertFalse(pending[0]["release"]["available"])
            return True
        with patch.object(update, "version_list", return_value=[STABLE]), patch.object(gui_bridge, "predownload_cached", side_effect=cached), redirect_stdout(output):
            gui_bridge.stream_availability(self.game)
        self.assertEqual(json.loads(output.getvalue().splitlines()[-1])["predownload"]["title"], "已下载")

    def test_uninstalled_bridge_routes_precheck_without_installation_guard(self):
        for action in ["precheck", "predownload"]:
            with patch.object(update, "GAMES", [self.game]), patch.object(update, "predownload_game", return_value="完成") as cache, patch.object(update, "process_game") as update_game, redirect_stdout(io.StringIO()) as output:
                self.assertEqual(gui_bridge.main([action, "hyg"]), 0)
                cache.assert_called_once()
                update_game.assert_not_called()
                self.assertTrue(json.loads(output.getvalue().splitlines()[-1])["ok"])

    def test_existing_game_stays_incremental_and_needs_next_branch(self):
        with tempfile.TemporaryDirectory() as tmp:
            cfg = Path(tmp) / "config.ini"
            cfg.write_text("[General]\ngame_version=1.0.0\n")
            game = dict(self.game, dir=tmp, config=str(cfg))
            plan = update.resource_plan(game, [STABLE, PRE])
            self.assertEqual(plan["mode"], "incremental")
            with self.assertRaisesRegex(RuntimeError, "暂未开放"):
                update.resource_plan(game, [STABLE])

    def test_unsupported_install_error_is_chinese_and_logs_details(self):
        reason = "unsupported_complete_content: hyg/cn runtime and generated metadata recipe not evidenced"
        with patch.object(first_install, "preview_install", side_effect=first_install.InstallError(reason, "unsupported_complete_content")), patch.object(update, "log") as log, redirect_stdout(io.StringIO()) as output:
            self.assertEqual(gui_bridge.main(["install-preview", "hyg", "/unused"]), 1)
        event = json.loads(output.getvalue().splitlines()[-1])
        self.assertEqual(event["error_code"], "unsupported_complete_content")
        self.assertIn("暂不能首次安装", event["user_message"])
        self.assertNotIn("runtime", event["user_message"])
        self.assertTrue(any(reason in str(call) for call in log.call_args_list))


if __name__ == "__main__":
    unittest.main()
