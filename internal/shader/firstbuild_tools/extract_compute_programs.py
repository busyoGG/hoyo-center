"""Extract metadata-indexed D3D11/D3D12 compute payloads; does not build PSOs."""
import argparse
import hashlib
import json
from pathlib import Path

from compute_metadata import parse, summarize


def extract(layout, objects, output, renderer=18, embedded_layout=False):
    nodes = json.loads(Path(layout).read_text())
    output = Path(output)
    output.mkdir()
    programs = output / "programs"
    programs.mkdir()
    records = []
    errors = []
    unique = set()
    for path in objects:
        path = Path(path)
        try:
            raw = path.read_bytes()
            owner_nodes = nodes
            if embedded_layout:
                metadata = json.loads(path.with_name(path.name.replace(".compute.raw", ".compute.json")).read_text())
                if metadata.get("typeTree"):
                    owner_nodes = [dict(type=n["m_Type"], name=n["m_Name"], size=n["m_ByteSize"], flags=n["m_MetaFlag"], level=n["m_Level"]) for n in metadata["typeTree"]]
            data = parse(raw, owner_nodes)
            data["variants"]["Array"] = [
                variant for variant in data["variants"]["Array"]
                if variant["targetRenderer"] == renderer
            ]
            checked = summarize(data)
            kernels = []
            for variant, validated in zip(data["variants"]["Array"], checked["variants"]):
                for kernel, detail in zip(variant["kernels"]["Array"], validated["kernels"]):
                    info = detail["program"]
                    if renderer == 18 and (not info or info["flavor"] != "DXIL" or not info.get("unity_binding_match")):
                        raise ValueError("D3D12 compute payload lacks verified DXIL binding metadata")
                    if renderer == 2 and (not info or info["flavor"] != "DXBC-tokenized" or info["stage"] != 5):
                        raise ValueError("D3D11 compute entry lacks tokenized compute bytecode")
                    code = bytes.fromhex(kernel["code"]["Array"]["hex"])
                    digest = detail["sha256"]
                    if digest not in unique:
                        (programs / (digest + ".dxbc")).write_bytes(code)
                        unique.add(digest)
                    kernels.append(detail)
            records.append(dict(raw=str(path.absolute()), raw_sha256=hashlib.sha256(raw).hexdigest(),
                                name=data["m_Name"], remaining=0, kernels=kernels))
        except (ValueError, KeyError, OSError) as error:
            errors.append(dict(raw=str(path.absolute()), error=str(error)))
    report = dict(objects=len(records), requested=len(objects), renderer=renderer, unique=len(unique), d3d12_unique=len(unique) if renderer == 18 else 0,
                  kernel_records=sum(len(row["kernels"]) for row in records), errors=errors,
                  complete_pso=False, rows=records,
                  scope=("Indexed DXIL payloads and exact declared bindings; not root-signature or driver verification" if renderer == 18 else "Indexed D3D11 compute entry payloads; not driver verification"))
    (output / "report.json").write_text(json.dumps(report, indent=2))
    (output / "layout.json").write_text(json.dumps(nodes, indent=2))
    if renderer == 2:
        import os
        (output / "dxbc").mkdir()
        for digest in sorted(unique):
            os.link(programs / (digest + ".dxbc"), output / "dxbc" / (digest + ".dxbc"))
        (output / "inventory.json").write_text(json.dumps({h: 5 for h in sorted(unique)}))
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--embedded-layout", action="store_true", help="Use each raw object sidecar type tree when present")
    parser.add_argument("--renderer", type=int, choices=(2,18), default=18)
    parser.add_argument("--layout", type=Path, required=True)
    parser.add_argument("--objects-list", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    objects = [line for line in args.objects_list.read_text().splitlines() if line]
    result = extract(args.layout, objects, args.output, args.renderer, args.embedded_layout)
    print(json.dumps({key: value for key, value in result.items() if key != "rows"}, indent=2))
    raise SystemExit(bool(result["errors"]))
