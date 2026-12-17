"""Resolve plain Git blobs to independent SHA-256 digests. No auth or model execution."""

import hashlib
import json
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import Request, urlopen


def check(f):
    url = f["url"]
    assert url.startswith("https://huggingface.co/") and "/resolve/" in url
    blob = f["sha256"].split(":")[1]
    assert len(blob) == 40 and all(c in "0123456789abcdef" for c in blob)
    path = Path("sha") / blob
    if path.exists():
        return 1
    size = f["size"]
    if size > 10_000_000:
        raise ValueError(f["path"])
    for attempt in range(4):
        try:
            req = Request(
                url.replace("/resolve/", "/raw/"),
                headers={"User-Agent": "SovereignCatalog/1.0 (metadata verification)"},
            )
            with urlopen(req, timeout=25) as r:
                assert urlsplit(r.geturl()).scheme == "https"
                b = r.read(size + 1)
            assert len(b) == size
            assert hashlib.sha1(b"blob %d\0" % size + b).hexdigest() == blob
            path.write_text(hashlib.sha256(b).hexdigest())
            time.sleep(0.35)
            return 1
        except Exception as e:
            if attempt == 3:
                print("Missing", f["path"], repr(e), flush=True)
                return 0
            time.sleep(65 if getattr(e, "code", 0) == 429 else 3**attempt)


if __name__ == "__main__":
    Path("sha").mkdir(exist_ok=True)
    rows = json.loads(Path(sys.argv[1]).read_bytes())
    with ThreadPoolExecutor(max_workers=3) as pool:
        print("Verified", sum(pool.map(check, rows)), "of", len(rows))
