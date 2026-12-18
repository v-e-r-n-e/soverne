"""Audit local OpenFace catalog and metainfo files. No trackers or network calls.

Usage: python3 -B tools/check_torrents.py snapshot.jsonl /path/to/torrents
Supply the public snapshot from https://openface.co/api/v1/snapshot/catalog.jsonl
and files named INFOHASH_V2.torrent. Only the hashes and sizes of the selected
files and their association with the peer metadata are checked. The downloader
checks actual file contents again when they are imported.
"""

import argparse
import hashlib
import json
import re
from pathlib import Path
from urllib.parse import unquote, urlsplit

import catalog

MAX_META = 24 * 1024 * 1024


def decode(data):
    """Read canonical bencode, retaining original info bytes for both hashes."""
    if len(data) > MAX_META:
        raise ValueError("metadata too large")
    pos, items, info = 0, 0, None

    def read(depth):
        nonlocal pos, items, info
        items += 1
        if depth > 64 or items > 800000 or pos >= len(data):
            raise ValueError("invalid metadata structure")
        code = data[pos:pos+1]
        pos += 1
        if code == b"i":
            end = data.index(b"e", pos, pos+22)
            digits = data[pos:end]
            if not re.fullmatch(rb"0|-?[1-9]\d*", digits):
                raise ValueError("invalid integer")
            pos = end + 1
            return int(digits)
        if code in (b"l", b"d"):
            obj = [] if code == b"l" else {}
            prior = None
            while data[pos:pos+1] != b"e":
                if code == b"l":
                    obj.append(read(depth+1))
                    continue
                k = read(depth+1)
                if not isinstance(k, bytes) or (prior is not None and k <= prior):
                    raise ValueError("ambiguous dictionary")
                prior = k
                start = pos
                obj[k] = read(depth+1)
                if depth == 0 and k == b"info":
                    info = data[start:pos]
            pos += 1
            return obj
        start = pos-1
        delim = data.index(b":", start, start+10)
        size = data[start:delim]
        if not re.fullmatch(rb"0|[1-9]\d*", size):
            raise ValueError("invalid string length")
        pos = delim+1+int(size)
        if pos > len(data):
            raise ValueError("truncated string")
        return data[delim+1:pos]

    doc = read(0)
    if pos != len(data) or not isinstance(doc, dict) or not info or not isinstance(doc[b"info"], dict):
        raise ValueError("missing or ambiguous info dictionary")
    return doc, info


def component(raw):
    name = raw.decode("utf-8")
    if name in ("", ".", "..") or any(ch in name for ch in "/\\:\0") or not name.isprintable():
        raise ValueError("unsafe filename")
    return name


def file_map(info):
    """Return regular v1 paths and lengths. Ignore only declared padding."""
    paths = {}
    n = 0
    for f in info[b"files"]:
        path = "/".join(map(component, f[b"path"]))
        size = f[b"length"]
        if not path or path in paths or size < 0 or b"symlink path" in f or b"l" in f.get(b"attr", b""):
            raise ValueError("invalid file")
        n += size
        if b"p" in f.get(b"attr", b""):
            if not path.startswith(".pad/"):
                raise ValueError("unexpected padding name")
            continue
        paths[path] = size
    piece = info[b"piece length"]
    if piece < 16384 or piece & (piece-1) or len(info[b"pieces"]) != 20*((n+piece-1)//piece):
        raise ValueError("invalid v1 piece table")
    return paths


def tree(branch, parent=()):
    if b"" in branch:
        leaf = branch[b""]
        if len(branch) != 1 or b"symlink path" in leaf or b"l" in leaf.get(b"attr", b""):
            raise ValueError("invalid v2 file")
        yield "/".join(parent), leaf
        return
    for name, child in branch.items():
        yield from tree(child, (*parent, component(name)))


def check_layers(doc, files):
    """Verify BEP 52 piece counts and roots without contacting peers."""
    layers = doc.get(b"piece layers")
    if not isinstance(layers, dict):
        raise ValueError("missing v2 piece layers")
    piece = doc[b"info"][b"piece length"]
    if piece < 16384 or piece & (piece - 1):
        raise ValueError("invalid v2 piece size")
    # Absent 16 KiB leaves are zero hashes. Fold them to the requested level.
    pad = bytes(32)
    for _ in range((piece // 16384).bit_length() - 1):
        pad = hashlib.sha256(pad + pad).digest()
    used = set()
    for leaf in files.values():
        size = leaf[b"length"]
        root = leaf.get(b"pieces root", b"")
        if not isinstance(root, bytes) or len(root) != (32 if size else 0):
            raise ValueError("invalid v2 file root")
        if size <= piece:
            continue
        count = (size + piece - 1) // piece
        layer = layers.get(root)
        if not isinstance(layer, bytes) or len(layer) != 32 * count:
            raise ValueError("invalid v2 piece layer length")
        used.add(root)
        nodes = [layer[i:i+32] for i in range(0, len(layer), 32)]
        nodes += [pad] * ((1 << (count - 1).bit_length()) - count)
        while len(nodes) > 1:
            nodes = [
                hashlib.sha256(nodes[i] + nodes[i+1]).digest()
                for i in range(0, len(nodes), 2)
            ]
        if nodes[0] != root:
            raise ValueError("v2 piece layer does not match its root")
    if set(layers) != used:
        raise ValueError("unexpected v2 piece layers")


def audit(m, contents, selected):
    doc, raw = decode(contents)
    v1 = hashlib.sha1(raw, usedforsecurity=False).hexdigest()
    v2 = hashlib.sha256(raw).hexdigest()
    if v1 != m["infohash_v1"] or v2 != m["infohash_v2"]:
        raise ValueError("torrent identity differs")
    info = doc[b"info"]
    if info.get(b"meta version") != 2 or info.get(b"private", 0):
        raise ValueError("expected a public hybrid torrent")
    name = component(info[b"name"])
    expected = {f["path"]: f for f in m["files"]}
    sizes = {p: f["size_bytes"] for p, f in expected.items()}
    entries = dict(tree(info[b"file tree"]))
    if (len(expected) != len(m["files"]) or sizes != file_map(info)
            or sizes != {p: v[b"length"] for p, v in entries.items()}
            or sum(sizes.values()) != m["total_size_bytes"]):
        raise ValueError("torrent files differ from the OpenFace snapshot")
    check_layers(doc, entries)
    for path, f in expected.items():
        if f["size_bytes"] and entries[path][b"pieces root"].hex() != f["pieces_root"]:
            raise ValueError("file root differs")
    prefix = urlsplit(m["upstream_url"]).path.rstrip("/") + "/resolve/" + m["revision"] + "/"
    for f in selected:
        u = urlsplit(f["url"])
        if u.netloc != "huggingface.co" or not u.path.startswith(prefix):
            raise ValueError("publisher or revision mismatch")
        path = unquote(u.path[len(prefix):])
        mirror = expected.get(path)
        if not mirror or (f["sha256"], f["size"]) != (mirror["sha256"], mirror["size_bytes"]):
            raise ValueError("selected payload differs")
    return {
        "provider": "openface",
        "v1": v1,
        "v2": v2,
        "name": name,
        "files": len(expected),
        "bytes": sum(sizes.values()),
        "url": "https://openface.co/api/v1/torrents/" + v2 + ".torrent",
    }


def snapshots(snapshot):
    with snapshot.open("rb") as fp:
        while line := fp.readline(MAX_META+1):
            if len(line) > MAX_META:
                raise ValueError("metadata line too long")
            record = json.loads(line, object_pairs_hook=catalog.unique_object)
            if record.get("has_torrent_blob"):
                yield record["manifest"]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("torrents", type=Path)
    args = parser.parse_args()
    index = {}
    for path in (catalog.ROOT / "collections").glob("*.json"):
        group = json.loads(path.read_bytes())
        for i, src in enumerate(group["sources"]):
            if src["url"].startswith("https://huggingface.co/"):
                key = (src["url"].split("/tree/")[0], src["version"])
                index[key] = (group["id"], i, [f for f in group["files"] if f["source"] == i])
    for m in snapshots(args.snapshot):
        key = (m.get("upstream_url"), m.get("revision"))
        if key not in index:
            continue
        digest = m["infohash_v2"]
        if not re.fullmatch("[0-9a-f]{64}", digest):
            raise ValueError("invalid torrent digest")
        p = args.torrents / (digest + ".torrent")
        if not p.is_file():
            continue
        group, i, selected = index[key]
        with p.open("rb") as fp:
            record = audit(m, fp.read(MAX_META+1), selected)
        print(json.dumps({"group": group, "source": i, "torrent": record}, sort_keys=True))


if __name__ == "__main__":
    main()
