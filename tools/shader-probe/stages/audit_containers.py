"""Offline container inventory; de-duplicate by verified content hash.

Input directories must be separate completed scans/retries, not active inputs.
Source JSONL and scan errors remain authoritative for resource completeness;
this tool checks container coverage only and never declares prewarm success.
"""
import hashlib
import json
from collections import Counter
from pathlib import Path
from dx_container import inspect


def audit(roots):
    known = {}
    errors = []
    counts = Counter()
    embedded = 0
    for root in roots:
        directory = Path(root) / 'dxbc'
        if not directory.is_dir() or directory.is_symlink():
            raise ValueError(f'missing/linked dxbc directory: {directory}')
        for path in sorted(directory.glob('*.dxbc')):
            if not path.is_file() or path.is_symlink():
                raise ValueError(f'non-regular container: {path}')
            raw = path.read_bytes()
            digest = hashlib.sha256(raw).hexdigest()
            if path.stem != digest:
                errors.append(dict(source=str(path), error='content hash differs from filename'))
                continue
            if digest in known:
                continue
            try:
                result = inspect(raw)
            except (ValueError, UnicodeDecodeError) as error:
                errors.append(dict(source=str(path), error=str(error)))
                continue
            known[digest] = dict(source=str(path), bytes=len(raw),
                                 flavor=result['flavor'], stage=result['stage'])
            counts[f"{result['flavor']}-stage{result['stage']}"] += 1
            embedded += result['embedded_root_signature']
    return dict(unique=len(known), counts=dict(counts), embedded_roots=embedded,
                errors=errors, programs=known, complete_pso=False)


if __name__ == '__main__':
    import argparse
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('roots', nargs='+', type=Path)
    args = parser.parse_args()
    print(json.dumps(audit(args.roots), ensure_ascii=False, indent=2))
