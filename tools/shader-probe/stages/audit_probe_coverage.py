"""Audit probe command shapes, not driver compilation success.

Standalone graphics stages may only register background shader libraries.
A successful D3D event cannot prove these libraries finished compiling.
"""
from collections import Counter


def audit_lines(lines):
    counts = Counter()
    for line in lines:
        if not line.strip():
            raise ValueError('empty command')
        stages = set()
        for token in line.split():
            stage, sep, key = token.partition('=')
            if not sep or stage not in ('vs','ps','cs','hs','ds','gs') or stage in stages:
                raise ValueError('invalid/duplicate stage')
            if len(key) != 64 or any(c not in '0123456789abcdef' for c in key):
                raise ValueError('invalid shader hash')
            stages.add(stage)
        if 'cs' in stages:
            if stages != {'cs'}:
                raise ValueError('mixed compute/graphics')
            counts['compute_dispatch_candidate'] += 1
        elif 'vs' not in stages:
            counts['graphics_without_vs_registration_only'] += 1
        else:
            counts['graphics_pipeline_candidate'] += 1
        counts['total'] += 1
    return dict(counts)


if __name__ == '__main__':
    import argparse
    import json
    from pathlib import Path
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('batches', type=Path, nargs='+')
    args = parser.parse_args()
    rows = []
    for path in args.batches:
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 1024*1024:
            raise ValueError('unsafe/oversized batch')
        rows.append(dict(batch=str(path), **audit_lines(path.read_text().splitlines())))
    print(json.dumps(rows, indent=2))
