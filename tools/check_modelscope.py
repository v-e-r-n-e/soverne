"""Recheck immutable ModelScope HTTPS mirrors against public commit inventories.

Run with a compiled catalog file. This optional release check reads metadata only.
The downloader still checks SHA-256 after every complete transfer.
"""

import argparse
import gzip
import json
import re
import time
from collections import defaultdict
from pathlib import Path
from urllib.parse import quote, unquote, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener


ORIGIN = "https://modelscope.cn"
MIRROR = re.compile(
    r"/models/([A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*)"
    r"/resolve/([0-9a-f]{40})/(.+)"
)
MAX_METADATA = 3 * 1024**2


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def identity(url):
    """Return repository, commit and decoded path for a pinned ModelScope URL."""
    u = urlsplit(url)
    match = MIRROR.fullmatch(u.path)
    if not match or url != ORIGIN + u.path:
        raise ValueError("expected an immutable ModelScope URL without a query")
    repo, commit, raw = match.groups()
    path = unquote(raw, errors="strict")
    if (
        quote(path, safe="/") != raw
        or any(p in ("", ".", "..") for p in path.split("/"))
        or "\\" in path
        or not path.isprintable()
    ):
        raise ValueError("noncanonical file path")
    return repo, commit, path


def remote(repo, commit):
    """Request a specific commit anonymously, without downloading model files."""
    url = f"{ORIGIN}/api/v1/models/{repo}/repo/files?Revision={commit}&Recursive=true"
    request = Request(
        url,
        headers={"User-Agent": "Soverne catalog verifier", "Accept-Encoding": "identity"},
    )
    with build_opener(NoRedirect()).open(request, timeout=30) as response:
        data = response.read(MAX_METADATA + 1)
    if len(data) > MAX_METADATA:
        raise ValueError("unexpectedly large ModelScope inventory")
    info = json.loads(data)
    if info["Code"] != 200 or not info["Success"]:
        raise ValueError(f"ModelScope has no public inventory for {repo} at {commit}")
    return info["Data"]["Files"]


def check(catalog, lookup=remote, delay=0.6):
    mirrors = defaultdict(list)
    total = size = 0
    for group in catalog["groups"]:
        for record in group["files"]:
            for url in record.get("mirrors", []):
                if urlsplit(url).hostname != "modelscope.cn":
                    continue
                repo, revision, name = identity(url)
                mirrors[repo, revision].append((name, record))
    if not mirrors:
        raise ValueError("no ModelScope mirrors to verify in this catalog")
    for i, (key, pairs) in enumerate(sorted(mirrors.items())):
        if i and delay:
            time.sleep(delay)
        seen = {}
        for item in lookup(*key):
            if item.get("Type") != "blob" or item.get("InCheck"):
                continue
            if item["Path"] in seen:
                raise ValueError(f"ambiguous inventory for {key[0]}")
            seen[item["Path"]] = (item.get("Size"), item.get("Sha256"))
        for name, record in pairs:
            if seen.get(name) != (record["size"], record["sha256"]):
                raise ValueError(f"missing or different mirror for {record['path']}")
            size += record["size"]
            total += 1
    return total, size, len(mirrors)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("catalog", type=Path, help="compiled catalog.json or catalog.json.gz")
    args = parser.parse_args()
    body = args.catalog.read_bytes()
    if args.catalog.suffix == ".gz":
        body = gzip.decompress(body)
    files, size, commits = check(json.loads(body))
    print(f"Matched size and SHA-256 for {files:,} paths and {size:,} bytes across {commits} ModelScope commits.")


if __name__ == "__main__":
    main()
