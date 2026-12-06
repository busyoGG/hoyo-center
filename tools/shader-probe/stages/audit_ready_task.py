"""Cross-check a completed probe task; never activate a game cache."""
import argparse
import hashlib
import json
from pathlib import Path

from audit_batch_evidence import audit


def sha256(path):
    with path.open('rb') as source:
        return hashlib.file_digest(source, 'sha256').hexdigest()


def audit_ready_task(task):
    task = Path(task).absolute()
    ready_path = task / 'ready.json'
    ready = json.loads(ready_path.read_text())
    if ready['state'] != 'ready':
        raise ValueError('task is not ready')
    reports = sorted(task.glob('verification-round-*.json'))
    if not reports:
        raise ValueError('no verification report')
    report_path = reports[-1]
    report = json.loads(report_path.read_text())
    if report['total'] != ready['chains'] or report['missed_batches']:
        raise ValueError('final verification report is incomplete or has misses')
    evidence = audit(task, round_number=report['round'], total=ready['chains'], logs=True)
    if evidence['coverage']['remaining_items'] or evidence['batches_with_misses']:
        raise ValueError('verification evidence is incomplete or has misses')
    folder = task / ('verification-evidence-%d' % report['round'])
    manifests = [json.loads(p.read_text()) for p in sorted(folder.glob('*.log.json'))]
    recorded = {row['Batch']: row for row in report['Evidence']}
    actual = {row['Batch']: row for row in manifests}
    if len(recorded) != len(report['Evidence']) or recorded != actual:
        raise ValueError('report differs from batch manifests')
    hashes = {}
    for relative, expected in ready['library_files'].items():
        actual_hash = sha256(task / 'warm' / relative)
        if actual_hash != expected:
            raise ValueError('library hash changed: ' + relative)
        hashes[relative] = actual_hash
    if not hashes:
        raise ValueError('ready task has no libraries')
    return dict(task=str(task), game=ready['identity']['game'], items=ready['chains'],
                round=report['round'], batches=len(manifests),
                hits=sum(row['Hits'] for row in manifests),
                misses=sum(row['Misses'] for row in manifests),
                report_matches_manifests=True, logs_checked=True,
                ready_library_hashes_match=hashes,
                ready_sha256=sha256(ready_path), report_sha256=sha256(report_path),
                scope='Completed probe archive only; does not audit activation, game reads, or frame times.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('task', type=Path)
    args = parser.parse_args()
    print(json.dumps(audit_ready_task(args.task), indent=2))
