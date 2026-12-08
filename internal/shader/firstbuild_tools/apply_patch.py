"""Apply our exact pinned-source patch without requiring a system patch package."""
import re
import sys
from pathlib import Path

root, patch = map(Path, sys.argv[1:])
lines = patch.read_text().splitlines(keepends=True)
i = 0
while i < len(lines):
    if not lines[i].startswith('--- a/'):
        i += 1
        continue
    name = lines[i][6:].strip()
    i += 1
    if lines[i].strip() != '+++ b/' + name:
        raise ValueError('Patch path mismatch')
    path = root / name
    if '..' in Path(name).parts or Path(name).is_absolute():
        raise ValueError('Patch escapes source root')
    original = path.read_text().splitlines(keepends=True)
    output, cursor = [], 0
    i += 1
    while i < len(lines) and not lines[i].startswith('diff --git '):
        match = re.match(r'@@ -([0-9]+)(?:,[0-9]+)? [+][0-9]+(?:,[0-9]+)? @@', lines[i])
        if not match:
            i += 1
            continue
        offset = int(match.group(1)) - 1
        if offset < cursor:
            raise ValueError('Overlapping patch hunks')
        output.extend(original[cursor:offset])
        cursor = offset
        i += 1
        while i < len(lines) and not lines[i].startswith(('@@ ', 'diff --git ')):
            line = lines[i]
            if line.startswith((' ', '-')):
                if cursor >= len(original) or original[cursor] != line[1:]:
                    raise ValueError(f'Pinned source differs: {name}:{cursor+1}')
                cursor += 1
            if line.startswith((' ', '+')):
                output.append(line[1:])
            i += 1
    output.extend(original[cursor:])
    path.write_text(''.join(output))
