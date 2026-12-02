"""First-install tests use synthetic content and disposable directories only."""
import hashlib
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import first_install as install
import update


class ExecutionTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.games = self.root / 'games.json'
        self.games.write_text(json.dumps([{'code': 'fixture', 'name': 'Fixture', 'dir': None, 'config': None},
                                          {'code': 'other', 'dir': 'preserve', 'custom': 42}]))
        self.patches = [patch.object(update, 'WORK', self.root), patch.object(update, 'GAMES_FILE', self.games),
                        patch.object(update, 'REGION', 'cn'), patch.object(install, 'run_content', self.content)]
        for p in self.patches:
            p.start()
            self.addCleanup(p.stop)
        self.calls = []
        self.files = {'game.bin': b'offline fixture', 'config.ini': b'[General]\ngame_version=1.0.0\n'}
        self.target = self.root / 'target'

    def content(self, action, request):
        self.calls.append(action)
        if action == 'plan':
            return {'code': 'fixture', 'region': 'cn', 'version': '1.0.0', 'official_game_id': 'synthetic',
                    'categories': ['game', 'all audio'], 'installed_bytes': sum(map(len, self.files.values())),
                    'network_bytes': 100, 'cache_bytes': 100, 'assets': [], 'generated_artifacts': []}
        root = Path(request['payload_root'])
        if action == 'fetch':
            for name, value in self.files.items():
                (root / name).write_bytes(value)
            return {'type': 'install_fetched', 'plan_digest': request['plan_digest']}
        if set(p.name for p in root.iterdir()) != set(self.files):
            raise install.InstallError('unexpected inventory')
        for name, value in self.files.items():
            if (root / name).read_bytes() != value or (root / name).is_symlink():
                raise install.InstallError('corrupt inventory')
        return {'type': 'install_verified', 'plan_digest': request['plan_digest'], 'verified': True,
                'inventory_digest': 'synthetic-only', 'file_count': len(self.files), 'verified_bytes': 40}

    def preview(self):
        return install.preview_install('fixture', str(self.target))

    def apply(self, preview):
        return install.apply_install('fixture', preview['plan_id'], preview['plan_digest'])

    def test_confirm_publish_register_preserves_other_game(self):
        preview = self.preview()
        self.assertEqual(self.calls, ['plan'])
        result = self.apply(preview)
        self.assertTrue(result['ok'], result)
        self.assertEqual(result['state'], 'registered')
        games = json.loads(self.games.read_text())
        self.assertEqual(games[0]['dir'], str(self.target))
        self.assertEqual(games[1], {'code': 'other', 'dir': 'preserve', 'custom': 42})
        self.assertEqual(self.calls, ['plan', 'fetch', 'verify'])

    def test_digest_change_rejected_before_fetch(self):
        preview = self.preview()
        with self.assertRaises(install.InstallError):
            install.apply_install('fixture', preview['plan_id'], '0' * 64)
        self.assertEqual(self.calls, ['plan'])

    def test_enospc_no_fetch(self):
        preview = self.preview()
        with patch.object(install, 'capacity', side_effect=install.InstallError('ENOSPC')):
            result = self.apply(preview)
        self.assertFalse(result['ok'])
        self.assertEqual(self.calls, ['plan'])
        self.assertFalse(self.target.exists())

    def test_verification_failure_preserves_registry(self):
        preview = self.preview()
        before = self.games.read_bytes()
        original = self.content
        def tamper(action, request):
            if action == 'verify':
                (Path(request['payload_root']) / 'game.bin').write_bytes(b'corrupt')
            return original(action, request)
        with patch.object(install, 'run_content', tamper):
            result = self.apply(preview)
        self.assertFalse(result['ok'])
        self.assertEqual(before, self.games.read_bytes())
        self.assertFalse(self.target.exists())


class PublicationTests(ExecutionTests):
    def test_existing_nonempty_target_rejected(self):
        self.target.mkdir()
        (self.target / 'foreign').write_bytes(b'keep')
        with self.assertRaises(install.InstallError):
            self.preview()
        self.assertEqual((self.target / 'foreign').read_bytes(), b'keep')

    def test_initial_empty_directory(self):
        self.target.mkdir()
        self.assertTrue(self.apply(self.preview())['ok'])

    def test_foreign_target_after_confirmation(self):
        preview = self.preview()
        self.target.mkdir()
        (self.target / 'foreign').write_bytes(b'keep')
        self.assertFalse(self.apply(preview)['ok'])
        self.assertEqual((self.target / 'foreign').read_bytes(), b'keep')
        self.assertEqual(self.calls, ['plan'])

    def test_symlink_parent_rejected(self):
        link = self.root / 'link'
        link.symlink_to(self.root, target_is_directory=True)
        with self.assertRaises(OSError):
            install.preview_install('fixture', str(link / 'target'))

    def test_no_replace_errors_never_fallback(self):
        for number in (18, 17, 38):
            with self.subTest(errno=number), patch.object(install, 'rename_noreplace', side_effect=OSError(number, 'fixture')):
                preview = self.preview()
                result = self.apply(preview)
                self.assertFalse(result['ok'])
                self.assertFalse(self.target.exists())


class RegistrationTests(ExecutionTests):
    def test_failed_registration_retries_without_fetch(self):
        preview = self.preview()
        with patch.object(install, 'register', side_effect=OSError('fixture registry unavailable')):
            result = self.apply(preview)
        self.assertFalse(result['ok'])
        self.assertEqual(result['state'], 'published_unregistered')
        self.assertEqual(result['retry_action'], 'register')
        self.calls.clear()
        result = self.apply(preview)
        self.assertTrue(result['ok'], result)
        self.assertEqual(self.calls, ['verify'])

    def test_registration_conflict_not_overwritten(self):
        preview = self.preview()
        games = json.loads(self.games.read_text())
        games[0]['dir'] = 'competitor'
        self.games.write_text(json.dumps(games))
        result = self.apply(preview)
        self.assertFalse(result['ok'])
        self.assertEqual(result['state'], 'published_unregistered')
        self.assertEqual(json.loads(self.games.read_text())[0]['dir'], 'competitor')


class RecoveryTests(ExecutionTests):
    def test_complete_staging_recovers_before_verified_journal_with_low_space(self):
        import types
        for interrupted in ("fetch", "verify"):
            with self.subTest(interrupted=interrupted):
                self.target = self.root / ("target-" + interrupted)
                preview = self.preview()
                original = self.content
                def interrupt(action, request):
                    result = original(action, request)
                    if action == interrupted:
                        raise install.InstallError("simulated interruption before verified journal")
                    return result
                with patch.object(install, 'run_content', interrupt):
                    self.assertFalse(self.apply(preview)['ok'])
                self.calls.clear()
                tight = types.SimpleNamespace(f_frsize=4096, f_bsize=4096, f_bavail=1)
                with patch.object(install.os, 'fstatvfs', return_value=tight):
                    result = self.apply(preview)
                self.assertTrue(result['ok'], result)
                self.assertEqual(self.calls, ['verify'])
                # Next subcase represents a separate uninstalled game fixture.
                games = json.loads(self.games.read_text())
                games[0].update(dir=None, config=None)
                self.games.write_text(json.dumps(games))

    def test_incomplete_staging_still_needs_download_space(self):
        import types
        preview = self.preview()
        with patch.object(install, 'run_content', side_effect=install.InstallError('interrupted fetch')):
            self.assertFalse(self.apply(preview)['ok'])
        self.calls.clear()
        tight = types.SimpleNamespace(f_frsize=4096, f_bsize=4096, f_bavail=1)
        with patch.object(install.os, 'fstatvfs', return_value=tight), \
             patch.object(install, 'capacity', wraps=install.capacity) as check_space:
            result = self.apply(preview)
        self.assertFalse(result['ok'])
        check_space.assert_called_once()
        self.assertEqual(self.calls, ['verify'])
        self.assertFalse(self.target.exists())

    def test_rename_then_journal_failure_reconciles_inode(self):
        preview = self.preview()
        real = install.rename_noreplace
        def crash(*args):
            real(*args)
            raise OSError('simulated crash after rename')
        with patch.object(install, 'rename_noreplace', crash):
            self.assertFalse(self.apply(preview)['ok'])
        self.calls.clear()
        self.assertTrue(self.apply(preview)['ok'])
        self.assertEqual(self.calls, ['verify'])

    def test_corrupted_published_target_never_registers(self):
        preview = self.preview()
        with patch.object(install, 'register', side_effect=OSError('registry')):
            self.apply(preview)
        (self.target / 'config.ini').write_bytes(b'wrong version')
        self.calls.clear()
        self.assertFalse(self.apply(preview)['ok'])
        self.assertEqual(self.calls, ['verify'])
        self.assertIsNone(json.loads(self.games.read_text())[0]['dir'])

    def test_foreign_inode_not_owned(self):
        preview = self.preview()
        with patch.object(install, 'register', side_effect=OSError('registry')):
            self.apply(preview)
        self.target.rename(self.root / 'published-moved')
        self.target.mkdir()
        (self.target / 'foreign').write_bytes(b'keep')
        self.calls.clear()
        self.assertFalse(self.apply(preview)['ok'])
        self.assertEqual(self.calls, [])
        self.assertEqual((self.target / 'foreign').read_bytes(), b'keep')


    def job_dir(self, preview):
        return self.root / (".hoyo-install-" + preview["plan_id"])

    def test_crash_before_job_identity_recovers_without_refetch(self):
        preview = self.preview()
        self.job_dir(preview).mkdir(mode=0o700)
        self.calls.clear()
        result = self.apply(preview)
        self.assertTrue(result["ok"], result)
        self.assertEqual(self.calls, ["fetch", "verify"])

    def test_crash_before_payload_identity_recovers_without_refetch(self):
        preview = self.preview()
        job = self.job_dir(preview)
        job.mkdir(mode=0o700)
        (job / "payload").mkdir(mode=0o700)
        records = self.root / "install-jobs" / (preview["plan_id"] + ".json")
        record = json.loads(records.read_text())
        st = job.stat()
        record["journal"]["job_identity"] = [st.st_dev, st.st_ino]
        records.write_text(json.dumps(record))
        self.calls.clear()
        result = self.apply(preview)
        self.assertTrue(result["ok"], result)
        self.assertEqual(self.calls, ["fetch", "verify"])

    def test_foreign_content_in_orphan_job_dir_is_rejected(self):
        preview = self.preview()
        job = self.job_dir(preview)
        job.mkdir(mode=0o700)
        (job / "foreign").write_bytes(b"keep")
        self.calls.clear()
        result = self.apply(preview)
        self.assertFalse(result["ok"])
        self.assertEqual(self.calls, [])
        self.assertEqual((job / "foreign").read_bytes(), b"keep")


    def test_verified_retry_needs_no_second_installation_space(self):
        import types
        preview = self.preview()
        with patch.object(install, 'rename_noreplace', side_effect=OSError('interrupted publish')):
            self.assertFalse(self.apply(preview)['ok'])
        self.calls.clear()
        tight = types.SimpleNamespace(f_frsize=4096, f_bsize=4096, f_bavail=1)
        with patch.object(install.os, 'fstatvfs', return_value=tight):
            result = self.apply(preview)
        self.assertTrue(result['ok'], result)
        self.assertEqual(self.calls, ['verify'])


class HygExecutionTests(ExecutionTests):
    """End-to-end publication/registration with disposable synthetic content."""
    def setUp(self):
        super().setUp()
        games = json.loads(self.games.read_text())
        games[0].update(code='hyg', name='星布谷地')
        self.games.write_text(json.dumps(games))

    def content(self, action, request):
        result = super().content(action, request)
        if action == 'plan':
            result['code'] = 'hyg'
        return result

    def preview(self):
        return install.preview_install('hyg', str(self.target))

    def apply(self, preview):
        return install.apply_install('hyg', preview['plan_id'], preview['plan_digest'])

    def test_hyg_registration_failure_retry_does_not_fetch(self):
        preview = self.preview()
        with patch.object(install, 'register', side_effect=OSError('temporary registration error')):
            result = self.apply(preview)
        self.assertEqual(result['state'], 'published_unregistered')
        self.assertFalse(result['ok'])
        self.calls.clear()
        result = self.apply(preview)
        self.assertTrue(result['ok'], result)
        self.assertEqual(self.calls, ['verify'])
        saved = json.loads(self.games.read_text())
        self.assertEqual(saved[0]['code'], 'hyg')
        self.assertEqual(saved[0]['dir'], str(self.target))
        self.assertEqual(saved[1]['dir'], 'preserve')



if __name__ == '__main__':
    unittest.main()
