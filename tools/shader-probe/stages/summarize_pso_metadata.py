#!/usr/bin/env python3
"""Summarize real metadata coverage; never synthesizes PSOs or root signatures."""
from collections import Counter
import json
from pathlib import Path
import sys


def summarize(*roots):
    result = dict(objects=0, passes=0, passes_with_state=0, programs=0,
                  programs_with_bindings=0, objects_with_tail=0, malformed=[],
                  program_kinds={}, platforms={}, complete_pso=False)
    kinds, platforms = Counter(), Counter()
    paths = [p for root in roots for p in Path(root).glob('*.parsed.json')]
    seen = set()
    for path in sorted(paths):
        if path.name in seen:
            raise ValueError('Duplicate metadata identity: ' + path.name)
        seen.add(path.name)
        try:
            if path.is_symlink() or path.stat().st_size > 256 * 1024 * 1024:
                raise ValueError('Unsafe metadata input')
            data = json.loads(path.read_text())
            if not isinstance(data.get('passes'), list):
                raise ValueError('Missing pass array')
            result['objects'] += 1
            result['objects_with_tail'] += bool(data.get('remaining'))
            platforms.update(data.get('platforms', []))
            for row in data['passes']:
                result['passes'] += 1
                result['passes_with_state'] += row.get('state') is not None
                for stage in ('vs', 'ps', 'hs', 'ds', 'gs'):
                    for program in row.get(stage) or []:
                        result['programs'] += 1
                        result['programs_with_bindings'] += program.get('bindings') is not None
                        kinds[str(program.get('kind'))] += 1
        except (OSError, ValueError, TypeError, KeyError) as error:
            result['malformed'].append(dict(file=path.name, error=str(error)))
    result['program_kinds'] = dict(kinds)
    result['platforms'] = dict(platforms)
    return result


if __name__ == '__main__':
    print(json.dumps(summarize(*sys.argv[1:]), ensure_ascii=False, indent=2))
