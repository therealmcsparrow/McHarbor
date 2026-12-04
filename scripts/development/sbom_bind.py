# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.

import argparse
import hashlib
import json
import os
import sys


def sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as fh:
        for block in iter(lambda: fh.read(1 << 20), b""):
            digest.update(block)
    return digest.hexdigest()


def root_id(slug):
    return "SPDXRef-Package-" + slug


def bind(doc, slug, version, tarball):
    """Add the tarball as the document's root package, so the signed SBOM names the
    exact bytes it describes and the pairing can be checked without the index."""
    name = os.path.basename(tarball)
    ident = root_id(slug)
    packages = [p for p in doc.get("packages", []) if p.get("SPDXID") != ident]
    packages.insert(0, {
        "SPDXID": ident,
        "name": slug,
        "versionInfo": version,
        "packageFileName": name,
        "downloadLocation": "NOASSERTION",
        "filesAnalyzed": False,
        "checksums": [{"algorithm": "SHA256", "checksumValue": sha256_file(tarball)}],
        "licenseConcluded": "NOASSERTION",
        "licenseDeclared": "NOASSERTION",
        "copyrightText": "NOASSERTION",
    })
    doc["packages"] = packages
    rels = [r for r in doc.get("relationships", [])
            if not (r.get("relationshipType") == "DESCRIBES" and r.get("spdxElementId") == "SPDXRef-DOCUMENT")]
    rels.insert(0, {"spdxElementId": "SPDXRef-DOCUMENT", "relationshipType": "DESCRIBES",
                    "relatedSpdxElement": ident})
    for p in packages[1:]:
        rels.append({"spdxElementId": ident, "relationshipType": "CONTAINS",
                     "relatedSpdxElement": p["SPDXID"]})
    doc["relationships"] = rels
    doc["name"] = name
    return doc


def bound_checksum(doc, slug, tarball_name):
    """Return the SHA-256 the document binds to its tarball, or raise ValueError."""
    if not isinstance(doc, dict) or not str(doc.get("spdxVersion", "")).startswith("SPDX-2."):
        raise ValueError("not an SPDX 2.x document")
    for p in doc.get("packages", []):
        if p.get("SPDXID") != root_id(slug):
            continue
        if p.get("packageFileName") != tarball_name:
            raise ValueError("SBOM names %r, not %s" % (p.get("packageFileName"), tarball_name))
        sums = [c.get("checksumValue") for c in p.get("checksums", []) if c.get("algorithm") == "SHA256"]
        if len(sums) != 1 or not isinstance(sums[0], str):
            raise ValueError("SBOM root package has no single SHA256 checksum")
        return sums[0].lower()
    raise ValueError("SBOM has no %s package" % root_id(slug))


def verify_file(sbom_path, slug, tarball_path):
    with open(sbom_path, encoding="utf-8") as fh:
        doc = json.load(fh)
    want = bound_checksum(doc, slug, os.path.basename(tarball_path))
    got = sha256_file(tarball_path)
    if want != got:
        raise ValueError("SBOM is bound to tarball sha256 %s, but %s is %s"
                         % (want, os.path.basename(tarball_path), got))


def main(argv):
    top = argparse.ArgumentParser(prog="sbom_bind.py")
    sub = top.add_subparsers(dest="cmd", required=True)
    b = sub.add_parser("bind")
    for n in ("in", "out", "slug", "version", "tarball"):
        b.add_argument("--" + n, required=True)
    v = sub.add_parser("verify")
    for n in ("sbom", "slug", "tarball"):
        v.add_argument("--" + n, required=True)
    args = top.parse_args(argv)
    try:
        if args.cmd == "bind":
            with open(getattr(args, "in"), encoding="utf-8") as fh:
                doc = json.load(fh)
            doc = bind(doc, args.slug, args.version, args.tarball)
            with open(args.out, "w", encoding="utf-8", newline="\n") as fh:
                json.dump(doc, fh, indent=2, ensure_ascii=False)
                fh.write("\n")
        else:
            verify_file(args.sbom, args.slug, args.tarball)
    except (ValueError, OSError) as exc:
        print("sbom_bind: %s" % exc, file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
