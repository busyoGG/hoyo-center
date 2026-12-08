"""Read indexed compute payloads using the object schema or audited legacy schema."""
import json
from pathlib import Path
from compute_metadata import parse
from dx_container import inspect


def extract_computes(root, game):
    for path in sorted((root / 'objects').glob('*.compute.json')):
        metadata = json.loads(path.read_text())
        raw = path.with_name(path.name.replace('.compute.json', '.compute.raw')).read_bytes()
        if metadata.get('typeTree'):
            nodes = [dict(type=n['m_Type'], name=n['m_Name'], size=n['m_ByteSize'], flags=n['m_MetaFlag'], level=n['m_Level']) for n in metadata['typeTree']]
        else:
            nodes = json.loads((Path(__file__).parent / 'compute_legacy.json').read_text())
            if game == 'hk4e':
                from gi_compute_layout import extend_legacy_layout
                nodes = extend_legacy_layout(nodes)
            elif game == 'hkrpg':
                from sr_compute_layout import extend_legacy_layout
                nodes = extend_legacy_layout(nodes)
        data = parse(raw, nodes)
        for variant in data['variants']['Array']:
            if variant['targetRenderer'] != 2: continue
            for kernel in variant['kernels']['Array']:
                for payload in (kernel['uniqueVariants']['Array'] if 'uniqueVariants' in kernel else [kernel]):
                    yield checked_code(payload)


def checked_code(kernel):
    code = bytes.fromhex(kernel['code']['Array']['hex'])
    details = inspect(code)
    if details['flavor'] != 'DXBC-tokenized' or details['stage'] != 5:
        raise ValueError('Indexed compute payload is not D3D11 compute')
    return code
