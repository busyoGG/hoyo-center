#!/usr/bin/env python3
"""Summarize unfinished verification logs; never marks a cache usable."""
import json
from pathlib import Path
import re
import sys


def summarize(root):
    result = dict(complete_batches=0, incomplete_batches=0, hits=0, misses=0, missed_batches=[], ready=False)
    for path in sorted(Path(root).glob('warm-batch-*.txt.log')):
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 16 * 1024 * 1024:
            raise ValueError('Unsafe log: ' + str(path))
        data = path.read_text(errors='replace')
        stats = re.findall(r'hits = ([0-9]+), misses = ([0-9]+)', data)
        status = re.search(r'RESULT total=([0-9]+) failed=([0-9]+)', data)
        if status is None or status[2] != '0' or not stats or 'err:' in data or ' FAIL ' in data:
            result['incomplete_batches'] += 1
            continue
        result['complete_batches'] += 1
        result['hits'] += sum(int(h) for h, _ in stats)
        misses = sum(int(m) for _, m in stats)
        result['misses'] += misses
        if misses:
            result['missed_batches'].append(path.name)
    return result


if __name__ == '__main__':
    print(json.dumps(summarize(sys.argv[1]), indent=2))
