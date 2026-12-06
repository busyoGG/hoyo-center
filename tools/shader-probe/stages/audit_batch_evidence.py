"""Read-only coverage and snapshot integrity audit; never marks caches usable."""
import argparse
import hashlib
import json
import stat
import re
from pathlib import Path


def check_log(folder, row, expected=None):
    log = Path(row['Log'])
    if log.parent != folder:
        raise ValueError('external verification log')
    info = log.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_size > 16 * 1024 * 1024:
        raise ValueError('unsafe verification log')
    blob = log.read_bytes()
    if 'LogSHA256' in row or 'LogBytes' in row:
        if row.get('LogBytes') != len(blob) or row.get('LogSHA256') != hashlib.sha256(blob).hexdigest():
            raise ValueError('log fingerprint mismatch')
    text = blob.decode(errors='replace')
    statuses = re.findall(r'RESULT total=([0-9]+) failed=([0-9]+)', text)
    stats = re.findall(r'hits = ([0-9]+), misses = ([0-9]+)', text)
    if len(statuses) != 1 or statuses[0][1] != '0' or not stats or 'err:' in text or ' FAIL ' in text:
        raise ValueError('invalid completed verification log')
    if expected is not None and int(statuses[0][0]) != expected:
        raise ValueError('log completed count differs from batch input')
    if sum(int(h) for h, _ in stats) != row['Hits'] or sum(int(m) for _, m in stats) != row['Misses']:
        raise ValueError('log counters differ from evidence')


def audit(task, round_number=1, total=None, logs=False):
    task = Path(task).absolute()
    if round_number not in (1, 2, 3):
        raise ValueError('invalid verification round')
    folder = task / ('verification-evidence-%d' % round_number)
    for path in (task, folder):
        if not stat.S_ISDIR(path.lstat().st_mode):
            raise ValueError('unsafe evidence directory')
    metadata = task / 'task.json'
    batch_size = 32
    if metadata.exists():
        value = json.loads(metadata.read_text()).get('batch_size', 32)
        if type(value) is not int or value not in (32, 256, 1024, 2048, 4096):
            raise ValueError('invalid task batch size')
        batch_size = value
    prefix = 'batch-'
    if metadata.exists():
        verification_size = json.loads(metadata.read_text()).get('verification_batch_size', 0)
        if verification_size:
            if type(verification_size) is not int or verification_size < 1:
                raise ValueError('invalid verification batch size')
            batch_size, prefix = verification_size, 'verify-batch-'
    compute = metadata.exists() and json.loads(metadata.read_text()).get('identity', {}).get('backend') == 'd3d12-compute-v1'
    input_pattern = (r'root=([0-9]+),([0-9]+),([0-9]+),([0-9]+) dxbc/([0-9a-f]{64})[.]dxbc' if compute else
                     r'(?:vs|ps|cs|hs|ds|gs)=[0-9a-f]{64}(?: (?:vs|ps|cs|hs|ds|gs)=[0-9a-f]{64})*')
    batches = {}
    files = set()
    total_bytes = 0
    snapshot_batches = 0
    missing_snapshots = []
    for path in sorted(folder.glob('*.log.json')):
        if not stat.S_ISREG(path.lstat().st_mode):
            raise ValueError('unsafe evidence manifest')
        data = json.loads(path.read_text())
        batch = data['Batch']
        if data['Round'] != round_number or not data['Complete']:
            raise ValueError('incomplete or wrong-round evidence: ' + batch)
        if batch in batches:
            raise ValueError('duplicate batch evidence: ' + batch)
        if logs:
            expected_count = None if total is None else min(batch_size, total-int(batch.removeprefix(prefix).removesuffix('.txt')))
            check_log(folder, data, expected_count)
        manifest = data.get('SnapshotFiles') or []
        if (data.get('Snapshots') or []) != [item['Path'] for item in manifest]:
            raise ValueError('snapshot list differs from fingerprints: ' + batch)
        for item in manifest:
            file = Path(item['Path'])
            if file.parent != folder or file in files:
                raise ValueError('external or duplicate snapshot')
            info = file.lstat()
            if not stat.S_ISREG(info.st_mode) or not 20 <= info.st_size <= 64 * 1024 * 1024:
                raise ValueError('unsafe snapshot')
            if info.st_size != item['Bytes'] or hashlib.sha256(file.read_bytes()).hexdigest() != item['SHA256']:
                raise ValueError('snapshot fingerprint mismatch')
            files.add(file)
            total_bytes += info.st_size
        if manifest:
            snapshot_batches += 1
        elif data['Misses']:
            missing_snapshots.append(batch)
        batches[batch] = dict(hits=data['Hits'], misses=data['Misses'])
    coverage = None
    if total is not None:
        if type(total) is not int or total <= 0:
            raise ValueError('invalid expected task count')
        expected = {(prefix + '%04d.txt') % start: min(batch_size, total-start) for start in range(0, total, batch_size)}
        actual = {p.name for p in task.glob(prefix + '*.txt')}
        if actual != set(expected) or set(batches) - set(expected):
            raise ValueError('missing or unexpected batch inputs/evidence')
        inputs = set()
        for name, count in expected.items():
            path = task / name
            if not stat.S_ISREG(path.lstat().st_mode):
                raise ValueError('unsafe batch input')
            lines = path.read_text().splitlines()
            if len(lines) != count or any(not re.fullmatch(input_pattern, line) for line in lines):
                raise ValueError('invalid batch contents: ' + name)
            if compute:
                for line in lines:
                    values = re.fullmatch(input_pattern, line).groups()
                    if any(int(n) > maximum for n, maximum in zip(values[:4], (255,255,255,63))):
                        raise ValueError('compute root binding count outside admitted range')
            for line in lines:
                if line in inputs:
                    raise ValueError('duplicate task input')
                inputs.add(line)
        completed = sum(expected[name] for name in batches)
        coverage = dict(expected_items=total, expected_batches=len(expected), completed_items=completed,
                        remaining_items=total-completed, remaining_batches=len(expected)-len(batches))
    return dict(logs_checked=logs, coverage=coverage, round=round_number, completed_batches=len(batches), snapshot_batches=snapshot_batches,
                snapshot_files=len(files), snapshot_bytes=total_bytes,
                batches_with_misses=sum(v['misses'] > 0 for v in batches.values()),
                misses_without_main_snapshot=missing_snapshots, usable=False,
                scope='Captured completed manifests only; not full task coverage or driver hit validation.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('task')
    parser.add_argument('--round', type=int, default=1)
    parser.add_argument('--total', type=int, help='Expected task count checked against batch inputs')
    parser.add_argument('--logs', action='store_true', help='Cross-check retained log counters and completed counts')
    args = parser.parse_args()
    print(json.dumps(audit(args.task, args.round, args.total, args.logs), indent=2))
