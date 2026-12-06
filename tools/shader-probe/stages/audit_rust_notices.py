"""Inventory actual normal/build Rust dependencies; missing notices block approval."""
import argparse
import hashlib
import json
import re
from pathlib import Path


def inventory(metadata, normal_tree):
    selected = set(re.findall(r'^([A-Za-z0-9_-]+) v([^\s]+)', normal_tree, re.M))
    if not selected:
        raise ValueError('empty normal/build dependency tree')
    packages = metadata.get('packages', [])
    rows = []
    for name, version in sorted(selected):
        matches = [p for p in packages if (p['name'], p['version']) == (name, version)]
        if len(matches) != 1:
            raise ValueError('dependency identity absent or ambiguous: ' + name)
        package = matches[0]
        root = Path(package['manifest_path']).parent
        notices = []
        for path in sorted(root.iterdir()):
            if path.suffix.lower() not in ('', '.txt', '.md') or not path.name.lower().startswith(('license', 'copying', 'notice', 'copyright')):
                continue
            if path.is_symlink():
                raise ValueError('notice must not be symlink: ' + str(path))
            if path.is_file():
                data = path.read_bytes()
                if not data.strip():
                    raise ValueError('empty notice: ' + str(path))
                notices.append(dict(file=path.name, size=len(data), sha256=hashlib.sha256(data).hexdigest()))
        rows.append(dict(name=name, version=version, declared_license=package.get('license'), source=package.get('source'), manifest=str(root / 'Cargo.toml'), notices=notices, missing_notice=not notices))
    return dict(packages=rows, missing_notices=[p['name'] for p in rows if p['missing_notice']], distribution_approved=False, warning='Inventory only: text, attribution, SPDX alternatives and transitive obligations require explicit audit.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('metadata')
    parser.add_argument('normal_tree')
    args = parser.parse_args()
    print(json.dumps(inventory(json.loads(Path(args.metadata).read_text()), Path(args.normal_tree).read_text()), indent=2))
