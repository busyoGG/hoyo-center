"""Audit serialized keyword domains; never infers legal joint variants or masks."""
import json
from pathlib import Path


def audit_pass(pa):
    names = {}
    for row in pa['nameIndices']:
        key, name = row['Value'], row['Key']
        if not isinstance(key, int) or isinstance(key, bool) or key < 0 or not isinstance(name, str):
            raise ValueError('Invalid name index')
        if key in names:
            raise ValueError('Duplicate name index')
        names[key] = name
    stages = {}
    for stage in ('vs', 'hs', 'ds', 'gs', 'ps'):
        domains = {}
        for domain in ('global', 'local'):
            indices = set()
            for record in pa.get(stage) or []:
                values = record.get(domain) or []
                if any(not isinstance(v, int) or isinstance(v, bool) or v < 0 for v in values):
                    raise ValueError('Invalid keyword index')
                if len(values) != len(set(values)):
                    raise ValueError('Duplicate keyword index in variant')
                indices.update(values)
            missing = indices - names.keys()
            if missing:
                raise ValueError('Keyword has no name index: ' + str(sorted(missing)))
            domains[domain] = [dict(index=v, name=names[v]) for v in sorted(indices)]
        stages[stage] = domains
    return dict(subshader=pa['si'], pass_index=pa['pi'], stages=stages,
                joint_variants_verified=False, inferred_stage_masks=False,
                scope='Serialized domain labels and name references only')


def audit(root):
    rows = []
    for path in sorted((root/'objects').glob('*.parsed.json')):
        meta = json.loads(path.read_text())
        if meta['remaining'] != 0:
            raise ValueError('Unparsed owner bytes')
        rows.append(dict(object=meta['id'], source=meta.get('source'),
                         passes=[audit_pass(pa) for pa in meta['passes']]))
    return dict(objects=rows, driver_verified=False, full_game_coverage=False)


if __name__ == '__main__':
    import argparse
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('root', type=Path)
    p.add_argument('output', type=Path)
    a = p.parse_args()
    result = audit(a.root)
    with a.output.open('x') as f:
        json.dump(result, f, indent=2)
    print('Audited owners:', len(result['objects']), '; no joint variant approval')
