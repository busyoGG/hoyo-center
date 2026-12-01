import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import first_install
import gui_bridge
import update


class PreviewBridgeTests(unittest.TestCase):
    def run_bridge(self, args):
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            code = gui_bridge.main(args)
        return code, [json.loads(line) for line in output.getvalue().splitlines()]

    def test_preview_unavailable_is_visible(self):
        with patch.object(first_install, 'preview_install', side_effect=first_install.InstallError('complete metadata absent')):
            code, events = self.run_bridge(['install-preview', 'hk4e', '/unused'])
        self.assertEqual(code, 1)
        self.assertEqual(events[-1]['type'], 'install_unavailable')
        self.assertNotIn('metadata absent', events[-1]['user_message'])
        self.assertIn('未确认安装成功', events[-1]['user_message'])
        self.assertEqual(events[-1]['error_code'], 'install_failed')

    def test_preview_categories_are_typed(self):
        for category, message in (('invalid_target', '目标目录必须为空'),
                                  ('insufficient_space', '空间不足'),
                                  ('unsupported_complete_content', 'unsupported_complete_content: x/y')):
            with patch.object(first_install, 'preview_install',
                              side_effect=first_install.InstallError(message, category)):
                code, events = self.run_bridge(['install-preview', 'hk4e', '/unused'])
            self.assertEqual(code, 1)
            self.assertEqual(events[-1]['error_code'], category)

    def test_preview_does_not_apply(self):
        with patch.object(first_install, 'preview_install', return_value={'type': 'install_plan'}), patch.object(first_install, 'apply_install') as apply:
            code, events = self.run_bridge(['install-preview', 'fixture', '/unused'])
        self.assertEqual(code, 0)
        self.assertEqual(events[-1]['type'], 'install_plan')
        apply.assert_not_called()


class ApplyBridgeTests(PreviewBridgeTests):
    def test_apply_retains_failed_publication_state(self):
        result = dict(type='install_result', ok=False, state='published_unregistered', retry_action='register')
        with patch.object(first_install, 'apply_install', return_value=result) as apply:
            code, events = self.run_bridge(['install-apply', 'fixture', 'plan', 'digest'])
        self.assertEqual(code, 1)
        self.assertEqual(events[-1], result)
        apply.assert_called_once_with('fixture', 'plan', 'digest')

    def test_invalid_identity_never_reports_success(self):
        with patch.object(first_install, 'apply_install', side_effect=first_install.InstallError('wrong digest')):
            code, events = self.run_bridge(['install-apply', 'fixture', 'plan', 'wrong'])
        self.assertEqual(code, 1)
        self.assertFalse(events[-1]['ok'])


class RecoveryBridgeTests(PreviewBridgeTests):
    def test_retry_requires_explicit_command(self):
        with patch.object(first_install, 'install_status', return_value={'type': 'install_state', 'state': 'published_unregistered'}), patch.object(first_install, 'retry_install') as retry:
            code, events = self.run_bridge(['install-status', 'fixture'])
        self.assertEqual(code, 0)
        retry.assert_not_called()
        self.assertEqual(events[-1]['state'], 'published_unregistered')


class DownloaderProtocolTests(unittest.TestCase):
    def script(self, directory, body):
        path = Path(directory) / 'fixture-downloader'
        path.write_text('#!/usr/bin/env python3\nimport sys,json\nrequest=json.load(sys.stdin)\n' + body)
        path.chmod(0o700)
        return path

    def test_install_receives_version_scoped_read_only_cache_source(self):
        body = '''import os
assert os.environ["HOYODOWN_INSTALL_CACHE_ROOT"]==request["expected_cache"]
assert os.environ["HOYODOWN_LEGACY_SPOOL_DIR"]==request["expected_legacy"]
print(json.dumps({"type":"install_fetched","plan_digest":"bound"}))
'''
        with tempfile.TemporaryDirectory() as temporary:
            spool = Path(temporary) / "chunks"
            request = dict(plan_digest="bound", plan=dict(code="hk4e", version="7.2.0"),
                           expected_cache=str(spool / "hk4e" / "7.2.0" / update.SOPHON_REGION / "full"),
                           expected_legacy=str(spool))
            with patch.object(update, "SPOOL", spool), patch.object(update, "BIN", self.script(temporary, body)):
                event = first_install.run_content("fetch", request)
            self.assertEqual(event["type"], "install_fetched")
            self.assertFalse(spool.exists(), "passing a cache source must not mutate it")

    def test_terminal_and_exit_and_digest_required(self):
        cases = [
            'print(json.dumps({"type":"install_verified","verified":True,"plan_digest":"bound","inventory_oracle_version":1,"inventory_digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","file_count":1,"verified_bytes":1}))\n',
            '',
            'print("not json")\n',
            'print(json.dumps({"type":"install_verified","verified":True,"plan_digest":"wrong"}))\n',
            'print(json.dumps({"type":"install_verified","verified":True,"plan_digest":"bound","inventory_oracle_version":1,"inventory_digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","file_count":1,"verified_bytes":1}));sys.exit(1)\n',
            'print(json.dumps({"type":"install_verified","verified":False,"plan_digest":"bound"}))\n',
            'print(json.dumps({"type":"install_verified","verified":True,"plan_digest":"bound","inventory_oracle_version":1,"inventory_digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","file_count":1,"verified_bytes":1}));print("{}")\n',
        ]
        with tempfile.TemporaryDirectory() as temporary:
            for index, body in enumerate(cases):
                with self.subTest(case=index), patch.object(update, 'BIN', self.script(temporary, body)):
                    if index == 0:
                        self.assertTrue(first_install.run_content('verify', {'plan_digest': 'bound'})['verified'])
                    else:
                        with self.assertRaises(first_install.InstallError):
                            first_install.run_content('verify', {'plan_digest': 'bound'})


if __name__ == '__main__':
    unittest.main()
