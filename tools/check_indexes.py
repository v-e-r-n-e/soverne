"""Confirm all model shards referenced by tensor indexes are in the pinned plan."""

import gzip
import hashlib
import json
import sys
import time
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit
from urllib.request import Request, urlopen

groups = json.loads(Path(sys.argv[1]).read_bytes())["groups"]
files = {x["path"]: x for g in groups for x in g["files"]}
cache = Path("verified-indexes")
cache.mkdir(exist_ok=True)
total = 0


def retrieve(f):
    global total
    target = cache / (f["sha256"] + ".gz")
    if target.is_file():
        b = gzip.decompress(target.read_bytes())
    else:
        total += f["size"]
        assert f["size"] < 80_000_000 and total < 190_000_000
        assert urlsplit(f["url"]).hostname == "huggingface.co"
        for i in range(3):
            try:
                with urlopen(
                    Request(
                        f["url"], headers={"User-Agent": "Sovereign/1.0 catalog index verification"}
                    ),
                    timeout=50,
                ) as r:
                    assert urlsplit(r.geturl()).scheme == "https"
                    b = r.read(f["size"] + 1)
                break
            except Exception:
                if i == 2:
                    raise
                time.sleep(3 * (i + 1))
        assert len(b) == f["size"] and hashlib.sha256(b).hexdigest() == f["sha256"]
        target.write_bytes(gzip.compress(b, compresslevel=2, mtime=0))
        time.sleep(0.22)
    assert len(b) == f["size"] and hashlib.sha256(b).hexdigest() == f["sha256"]
    return b


indexes = 0
shards = set()
for p, f in files.items():
    if not p.endswith(".safetensors.index.json"):
        continue
    d = json.loads(retrieve(f))
    assert d["weight_map"]
    need = {str(PurePosixPath(p).parent / x) for x in set(d["weight_map"].values())}
    missing = need - files.keys()
    if missing:
        raise SystemExit(f"{p} missing {len(missing)} files. First is {sorted(missing)[0]}")
    shards.update(need)
    indexes += 1
    if not indexes % 10:
        print(indexes, "indexes verified", flush=True)
print("Tensor indexes", indexes, "distinct weight files", len(shards), flush=True)
p = "paper-index/arxiv-complete/SHA256SUMS"
s = retrieve(files[p]).decode()
expected = {
    line[1].strip().lstrip("*").removeprefix("./"): line[0]
    for line in (row.split(maxsplit=1) for row in s.splitlines())
    if len(line) == 2
}
papers = 0
for p, f in files.items():
    if "/arxiv-complete/" not in p or not p.endswith(".parquet"):
        continue
    n = p.split("/arxiv-complete/")[1]
    assert expected[n] == f["sha256"], n
    papers += 1
print("Matched", papers, "arXiv Parquet digests against snapshot author list")
