"""Build the catalog and website index from reviewable collection manifests.

Uses only the Python standard library. No source URL is ever opened here.
"""

import argparse
import base64
import gzip
import hashlib
import json
import re
import sys
import unicodedata
from pathlib import Path
from urllib.parse import unquote, urlsplit

import assets

ROOT = Path(__file__).resolve().parents[1]
EDITION = "2026.12.2"
SECTIONS = ("tools", "models", "reference", "papers", "learning", "weights")
FIRST = (
    "first",
    "runners",
    "readers",
    "paperback",
    "paper-sample",
    "reader-apps",
    "qwen4b",
    "coder",
    "softwaredocs",
    "repair",
    "paper-index",
    "encyclopedia",
    "speech-tools",
    "whisper",
)
# A new file host warrants a separate review. A plan cannot add any URLs.
HOSTS = {
    "cdimage.debian.org",
    "codeload.github.com",
    "download.kiwix.org",
    "github.com",
    "huggingface.co",
    "modelscope.cn",
    "lb.download.kiwix.org",
    "files.pythonhosted.org",
    "download-r2.pytorch.org",
    "developer.download.nvidia.com",
    "releases.ubuntu.com",
    "snapshot.ubuntu.com",
    "cdimage.ubuntu.com",
    "openaipublic.blob.core.windows.net",
}
SOURCE_HOSTS = HOSTS | {
    "www.debian.org",
    "get.kiwix.org",
    "pypi.org",
    "pytorch.org",
    "docs.nvidia.com",
}
GROUP_KEYS = {
    "id",
    "title",
    "section",
    "tier",
    "trial",
    "note",
    "use",
    "sources",
    "files",
}
SOURCE_KEYS = {"name", "rights", "url", "version"}
FILE_KEYS = {"path", "sha256", "size", "source", "url"}
PLANS = (("large", 1), ("extra-large", 8), ("ultra", 24))


def require(condition, message):
    if not condition:
        raise ValueError(message)


def unique_object(pairs):
    obj = {}
    for key, value in pairs:
        require(key not in obj, f"duplicate JSON key {key!r}")
        obj[key] = value
    return obj


def compact(data):
    return (
        json.dumps(data, sort_keys=True, ensure_ascii=False, separators=(",", ":"))
        + "\n"
    ).encode()


def order(group):
    # Offer a usable core before the largest preservation copies.
    if group["id"] in FIRST:
        return 0, FIRST.index(group["id"]), 0
    return group["tier"], SECTIONS.index(group["section"]), group["bytes"]


def fields(obj, required, optional=()):
    require(isinstance(obj, dict), "expected an object")
    missing = required - obj.keys()
    extra = obj.keys() - required - set(optional)
    require(not missing, f"missing fields {sorted(missing)}")
    require(not extra, f"unexpected fields {sorted(extra)}")


def text(value, name, allow_blank=False):
    require(
        isinstance(value, str) and (allow_blank or value.strip()),
        f"missing or invalid {name}",
    )
    # Persian titles use the zero-width non-joiner. Never allow it in a path or URL.
    allowed = (
        {"\u200c"} if name in {"name", "keywords", "title", "note", "use"} else set()
    )
    require(
        not any(
            unicodedata.category(c) in ("Cc", "Cf") and c not in allowed for c in value
        ),
        f"control character in {name}",
    )


def address(value, hosts):
    text(value, "URL")
    u = urlsplit(value)
    require(
        u.scheme == "https" and u.hostname in hosts and u.netloc == u.hostname,
        "expected HTTPS on a reviewed host without credentials or a port",
    )
    require(
        not any(c.isspace() or c in "?#\\" for c in value),
        "URL contains a query, fragment, space or backslash",
    )
    decoded = unquote(u.path)
    require(
        decoded.startswith("/")
        and not {"..", "."}.intersection(decoded.split("/"))
        and "\\" not in decoded
        and not any(ord(c) < 32 for c in decoded),
        "unsafe URL path",
    )
    return u


def validate_path(path, group_id, used, directories):
    text(path, "path")
    require(
        path.startswith(group_id + "/") and len(path.encode()) <= 190,
        f"invalid collection path {path!r}",
    )
    for part in path.split("/"):
        require(
            part
            and not re.search(r"(?i)\.part(?:\.sov|\.rejected-[a-f0-9]{12})?$", part)
            and not re.search(r'[:<>|*?"#\\]', part)
            and part.rstrip(" .") == part,
            f"invalid path component {part!r}",
        )
        require(
            not re.match(r"^(con|prn|aux|nul|com\d|lpt\d)(\.|$)", part, re.IGNORECASE),
            f"reserved Windows name {part!r}",
        )
    key = unicodedata.normalize("NFC", path.casefold())
    parents = {p.as_posix() for p in Path(key).parents}
    require(
        key not in used and key not in directories and used.isdisjoint(parents),
        f"duplicate path or file/directory collision {path!r}",
    )
    directories.update(parents)
    used.add(key)


def validate(group, group_id, paths, directories, urls):
    fields(group, GROUP_KEYS, {"keywords", "tags", "systems", "arches", "serving"})
    assets.validate_hints(group)
    require(
        group["id"] == group_id and re.fullmatch("[a-z][a-z0-9-]{1,49}", group_id),
        "id must be a lowercase slug matching the filename",
    )
    require(group["section"] in SECTIONS, f"section must be one of {SECTIONS}")
    require(
        type(group["tier"]) is int and group["tier"] in (1, 2, 3),
        "tier must be 1, 2 or 3",
    )
    require(
        type(group["trial"]) is bool and (not group["trial"] or group["tier"] == 1),
        "trial must be a boolean and trial collections must be in large",
    )
    for k in ("title", "note", "use"):
        text(group[k], k)
    text(group.get("keywords", ""), "keywords", allow_blank=True)
    sources = group["sources"]
    require(isinstance(sources, list) and sources, "sources must be a nonempty array")
    for source in sources:
        fields(source, SOURCE_KEYS, {"torrents"})
        for k in ("name", "rights", "version"):
            text(source[k], k, allow_blank=k == "version")
        address(source["url"], SOURCE_HOSTS)

    if "serving" in group:
        require(
            isinstance(group["serving"], list) and group["serving"],
            "invalid serving notes",
        )
        serving_sources = set()
        for row in group["serving"]:
            fields(
                row,
                {"source", "engine", "hardware", "status", "note", "needs", "systems",
                 "profiles", "setup", "command", "references"},
                {"bySystem"},
            )
            assets.check_list(row["systems"], assets.SYSTEMS, "model target")
            j = row["source"]
            require(
                type(j) is int and 0 <= j < len(sources) and j not in serving_sources,
                "invalid model source",
            )
            serving_sources.add(j)
            for key in ("engine", "hardware", "note", "setup"):
                text(row[key], key)
            require(
                row["status"] in ("trial", "reviewed", "tested", "external"),
                "unknown launch status",
            )
            validate_recipe(row)
            names = row["needs"]
            require(
                isinstance(names, list)
                and names
                and all(
                    isinstance(n, str) and re.fullmatch("[a-z][a-z0-9-]{1,49}", n)
                    for n in names
                ),
                "invalid companion tools",
            )
            require(len(names) == len(set(names)), "repeated companion tool")
        if group["section"] in ("weights", "models"):
            require(
                len(serving_sources) == len(sources),
                "expected one launch note per model source",
            )
    elif group["section"] in ("weights", "models"):
        raise ValueError("model sources need setup instructions")
    files = group["files"]
    require(isinstance(files, list) and files, "files must be a nonempty array")
    for i, f in enumerate(files):
        try:
            fields(
                f, FILE_KEYS, {"mirrors", "name", "tags", "systems", "arches", "locks", "cid"}
            )
            if "name" in f:
                text(f["name"], "name")
            validate_path(f["path"], group_id, paths, directories)
            require(
                type(f["size"]) is int and 0 <= f["size"] < 10**12,
                "invalid byte length",
            )
            require(
                f["size"]
                or (
                    f["path"].endswith("/__init__.py")
                    and f["sha256"] == hashlib.sha256(b"").hexdigest()
                ),
                "unexplained zero-length file",
            )
            require(
                isinstance(f["sha256"], str)
                and re.fullmatch("[0-9a-f]{64}", f["sha256"]),
                "expected a lowercase SHA-256 digest",
            )
            j = f["source"]
            require(type(j) is int and 0 <= j < len(sources), "invalid source index")
            if "cid" in f:
                validate_cid(f)
            mirrors = f.get("mirrors", [])
            require(isinstance(mirrors, list), "mirrors must be an array of URLs")
            for url in [f["url"], *mirrors]:
                parsed = address(url, HOSTS)
                require(url not in urls, "duplicate URL")
                urls.add(url)
                if parsed.hostname == "modelscope.cn":
                    require(
                        url in mirrors and re.fullmatch(
                            r"/models/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/resolve/[a-f0-9]{40}/.+", parsed.path
                        ), "ModelScope mirrors must pin a specific commit"
                    )
                if parsed.hostname == "huggingface.co":
                    version = sources[j]["version"]
                    require(
                        re.fullmatch("[a-f0-9]{40}", version)
                        and "/resolve/" + version + "/" in parsed.path,
                        "Hugging Face files must pin the source revision",
                    )
        except ValueError as error:
            raise ValueError(f"files[{i}] {error}") from error

    for i, source in enumerate(sources):
        if "torrents" in source:
            validate_torrents(source, [f for f in files if f["source"] == i])


def validate_cid(f):
    cid = f["cid"]
    require(isinstance(cid, str) and re.fullmatch(r"b[a-z2-7]{58}", cid), "invalid CID")
    # CIDv1, raw or dag-pb, with a 32-byte SHA-256 multihash.
    decoded = base64.b32decode(cid[1:].upper() + "=" * 6)
    require(
        decoded[:4] in (bytes.fromhex("01551220"), bytes.fromhex("01701220"))
        and cid == "b" + base64.b32encode(decoded).decode().rstrip("=").lower(),
        "unsupported IPFS identifier",
    )
    if decoded[1] == 0x55:
        require(decoded[4:].hex() == f["sha256"], "raw CID differs from file hash")


def validate_torrents(source, selected):
    routes = source["torrents"]
    require(isinstance(routes, list) and routes and selected, "empty torrent listing")
    require(re.fullmatch("[0-9a-f]{40}", source["version"]), "torrents need a pinned revision")
    seen = set()
    for t in routes:
        fields(t, {"provider", "name", "v1", "bytes", "files"}, {"v2", "url"})
        provider = t["provider"]
        require(provider in {"openface", "pirateface", "duke"}, "unreviewed torrent index")
        require(provider not in seen, "duplicate torrent provider")
        seen.add(provider)
        require(isinstance(t["name"], str) and re.fullmatch(r"[a-zA-Z0-9_][A-Za-z0-9_@.+-]{0,195}", t["name"]), "unsafe torrent name")
        for key, size in (("v1", 40), ("v2", 64)):
            if key == "v2" and key not in t:
                continue
            require(isinstance(t[key], str) and len(t[key]) == size and re.fullmatch("[0-9a-f]+", t[key]), "invalid info hash")
        require(type(t["files"]) is int and len(selected) <= t["files"] < 10**7, "inconsistent torrent file count")
        require(type(t["bytes"]) is int and sum(f["size"] for f in selected) <= t["bytes"] < 2**53, "inconsistent torrent size")
        if provider == "openface":
            require("v2" in t and t.get("url") == "https://openface.co/api/v1/torrents/" + t["v2"] + ".torrent", "unmatched torrent URL")
        else:
            # The other indexes are magnet-only. Never pass tracker or web seed parameters through.
            require("url" not in t, "unexpected torrent URL")


DEVICES = {"cpu", "metal", "cuda", "rocm", "vulkan", "gb10", "rtxpro", "h100", "h200", "b200", "b300", "strix"}
EVIDENCE_HOSTS = {"github.com", "huggingface.co", "recipes.vllm.ai", "docs.vllm.ai", "docs.nvidia.com",
                  "hub.docker.com", "pypi.org", "cookbook.openai.com", "www.paddleocr.ai"}


def validate_recipe(row):
    profiles = row["profiles"]
    require(isinstance(profiles, list) and profiles, "missing hardware profiles")
    covered = set()
    for profile in profiles:
        fields(profile, {"device", "memory", "count", "systems"}, {"host"})
        require(profile["device"] in DEVICES, "unknown hardware")
        for k in ("memory", "host", "count"):
            n = profile.get(k, 1)
            require(type(n) is int and 1 <= n <= (32 if k == "count" else 8192), "invalid hardware amount")
        assets.check_list(profile["systems"], row["systems"], "hardware system")
        covered.update(profile["systems"])
    require(covered == set(row["systems"]), "missing hardware for a target system")
    require(isinstance(row.get("bySystem", {}), dict), "invalid system dependencies")
    for system, names in row.get("bySystem", {}).items():
        require(system in covered and isinstance(names, list) and names, "invalid system dependencies")
        require(all(isinstance(n, str) for n in names) and len(names) == len(set(names)), "invalid companion names")
    refs = row["references"]
    require(isinstance(refs, list) and 1 <= len(refs) <= 6, "expected setup references")
    for ref in refs:
        text(ref, "reference")
        u = urlsplit(ref)
        require(u.scheme == "https" and u.netloc in EVIDENCE_HOSTS and not any(c.isspace() or c == chr(92) for c in ref), "unreviewed reference URL")
    command = row["command"]
    require(isinstance(command, str) and len(command) <= 8192, "invalid command example")
    text(command.replace(chr(10), " "), "command example")


def compile_catalog(folder, proposals=None):
    # Proposed manifests shadow matching names only in the review copy.
    manifests = {path.name: path for path in folder.glob("*.json")}
    if proposals is not None:
        require(proposals.is_dir(), f"missing proposals directory {proposals}")
        for path in proposals.glob("*.json"):
            manifests[path.name] = path
    groups, keywords, variants = [], {}, {}
    paths, directories, urls = set(), set(), set()
    for name in sorted(manifests):
        path = manifests[name]
        try:
            require(
                path.is_file() and not path.is_symlink(), "expected a regular manifest"
            )
            group = json.loads(
                path.read_text(encoding="utf-8"), object_pairs_hook=unique_object
            )
            validate(group, path.stem, paths, directories, urls)
            variants[group["id"]] = assets.enrich(group)
        except ValueError as error:
            raise ValueError(f"{path.name} — {error}") from error
        group["bytes"] = sum(f["size"] for f in group["files"])
        group["count"] = len(group["files"])
        group["files"].sort(key=lambda f: (f["size"] >= 5_000_000, f["path"]))
        keywords[path.stem] = group.pop("keywords", "")
        groups.append(group)
    require(groups, f"no collection manifests in {folder}")
    groups.sort(key=order)
    by_id = {group["id"]: group for group in groups}
    for group in groups:
        for model in group.get("serving", []):
            extras = [name for names in model.get("bySystem", {}).values() for name in names]
            for tool in model["needs"] + extras:
                require(
                    tool in by_id
                    and by_id[tool]["section"] == "tools"
                    and by_id[tool]["tier"] <= group["tier"],
                    f"{group['id']} needs {tool} in the same or a smaller size",
                )
    trial = [g for g in groups if g["trial"]]
    require(
        trial and sum(g["bytes"] for g in trial) < 10**9,
        "trial must be nonempty and under 1 GB",
    )
    for tier, (name, tb) in enumerate(PLANS, 1):
        chosen = [g for g in groups if g["tier"] <= tier]
        used = sum(g["bytes"] for g in chosen)
        require(0 < used <= tb * 10**12, f"{name} exceeds its capacity or is empty")
    catalog = compact({"edition": EDITION, "groups": groups})
    index = []
    for group in groups:
        entry = {k: v for k, v in group.items() if k != "files"}
        entry["keywords"] = keywords[group["id"]]
        entry["variants"] = variants[group["id"]]
        index.append(entry)
    digest = hashlib.sha256(catalog).hexdigest()
    return catalog, compact({"edition": EDITION, "groups": index, "sha256": digest})


def report(index):
    data = json.loads(index)
    for tier, (name, _) in enumerate((("trial", 0), *PLANS)):
        chosen = [
            g for g in data["groups"] if (g["tier"] <= tier if tier else g["trial"])
        ]
        n = sum(g["count"] for g in chosen)
        size = sum(g["bytes"] for g in chosen)
        print(f"{name:12} {len(chosen):3} collections  {n:5} files  {size:16,} bytes")
    print("Catalog SHA-256", data["sha256"])


def review(folder, proposals):
    _, before = compile_catalog(folder)
    _, after = compile_catalog(folder, proposals)
    current = json.loads(before)["groups"]
    proposed = json.loads(after)["groups"]
    report(after)

    def amount(groups, tier):
        return sum(
            g["bytes"] for g in groups if (g["tier"] <= tier if tier else g["trial"])
        )

    for tier, (label, _) in enumerate((("trial", 0), *PLANS)):
        change = amount(proposed, tier) - amount(current, tier)
        print(f"{label:12} {change:+,} bytes")
    names = sorted(path.stem for path in proposals.glob("*.json"))
    print("Proposals", ", ".join(names) if names else "(none)")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "output",
        type=Path,
        nargs="?",
        help="directory for generated catalog and index files",
    )
    parser.add_argument("--collections", type=Path, default=ROOT / "collections")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--check", action="store_true", help="compare with the embedded catalog"
    )
    mode.add_argument(
        "--update", action="store_true", help="update the catalog embedded by Go"
    )
    mode.add_argument(
        "--review",
        action="store_true",
        help="check proposed changes without touching the release",
    )
    args = parser.parse_args()
    if args.review:
        if args.output:
            parser.error("--review performs no writes. Omit the output directory.")
        review(args.collections, ROOT / "proposals")
        return
    catalog, index = compile_catalog(args.collections)
    report(index)
    target = ROOT / "catalog.json.gz"
    if args.check:
        require(
            gzip.decompress(target.read_bytes()) == catalog,
            "catalog.json.gz is stale. Run python3 -B tools/catalog.py --update and review the totals.",
        )
    if args.output or args.update:
        packed = gzip.compress(catalog, compresslevel=9, mtime=0)
        if args.update:
            target.write_bytes(packed)
        if args.output:
            args.output.mkdir(parents=True, exist_ok=True)
            (args.output / "catalog.json").write_bytes(catalog)
            (args.output / "catalog.json.gz").write_bytes(packed)
            (args.output / "index.json").write_bytes(index)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, EOFError) as error:
        sys.exit(str(error))
