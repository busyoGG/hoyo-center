#!/usr/bin/env python3
"""Report observed Unity metadata without inventing a D3D12 PSO."""
import json
from pathlib import Path
import sys


def audit(path):
    data = json.loads(Path(path).read_text())
    passes = []
    for item in data.get('passes', []):
        stages = {}
        for stage in ('vs', 'hs', 'ds', 'gs', 'ps'):
            programs = item.get(stage) or []
            stages[stage] = [dict(kind=p.get('kind'), blob=p.get('blob'),
                                  has_bindings=p.get('bindings') is not None) for p in programs]
        passes.append(dict(subshader=item['si'], index=item['pi'],
                           has_render_state=item.get('state') is not None, stages=stages))
    return dict(source=data.get('source'), shader=data.get('name'),
                remaining=data.get('remaining'), passes=passes, complete_pso=False,
                missing=['verified D3D12 root-signature layout',
                         'runtime attachment formats and sample count',
                         'material state overrides and input layout'])


if __name__ == '__main__':
    print(json.dumps([audit(p) for p in sys.argv[1:]], ensure_ascii=False, indent=2))
