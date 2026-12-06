"""Read-only cache open trace summary; never attributes hit counters to a namespace."""
import argparse
import collections
import json
import re

OPEN = re.compile(r'^(?P<pid>\d+) +openat\([^,]+, "(?P<path>[^"\n]+)", (?P<flags>[^\n]+?)\) += (?P<result>-?\d+)')
RESUMED = re.compile(r'^(?P<pid>\d+) +<\.\.\. openat resumed>.*?\) += (?P<result>-?\d+)')
PENDING = re.compile(r'^(?P<pid>\d+) +openat\([^,]+, "(?P<path>[^"\n]+)", (?P<flags>.*?) <unfinished \.\.\.>')


def summarize(lines):
    counts = collections.Counter()
    pending = {}
    examples = {}

    def record(pid, path, flags, result):
        if 'radv_builtin_shaders/' in path:
            namespace = 'radv_builtin_shaders'
        elif 'mesa_shader_cache_db/' in path:
            namespace = 'mesa_shader_cache_db'
        elif 'mesa_shader_cache_sf/' in path:
            namespace = path.split('mesa_shader_cache_sf/', 1)[1].split('/')
            namespace = 'mesa_shader_cache_sf/' + '/'.join(namespace[:2])
        else:
            return
        kind = 'readonly_library' if path.endswith(('hoyo_pairs.foz', 'hoyo_pairs_idx.foz')) else 'other'
        mode = 'readonly' if 'O_RDONLY' in flags and 'O_RDWR' not in flags and 'O_WRONLY' not in flags else 'writable'
        status = 'unresolved' if result is None else ('success' if result >= 0 else 'failed')
        key = '|'.join((namespace, kind, mode, status))
        counts[key] += 1
        examples.setdefault(key, dict(pid=pid, path=path, flags=flags, result=result))

    for line in lines:
        match = OPEN.match(line)
        if match:
            record(match['pid'], match['path'], match['flags'], int(match['result']))
            continue
        match = PENDING.match(line)
        if match:
            if match['pid'] in pending:
                record(match['pid'], *pending.pop(match['pid']), None)
            pending[match['pid']] = (match['path'], match['flags'])
            continue
        match = RESUMED.match(line)
        if match and match['pid'] in pending:
            record(match['pid'], *pending.pop(match['pid']), int(match['result']))
    for pid, (path, flags) in pending.items():
        record(pid, path, flags, None)
    return dict(counts=dict(counts), examples=examples,
                scope='open evidence only; no attribution of Mesa hit/miss counters')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('trace')
    args = parser.parse_args()
    with open(args.trace, errors='replace') as stream:
        print(json.dumps(summarize(stream), indent=2))
