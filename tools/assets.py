"""Build searchable asset labels and exact, nonoverlapping OS subtotals."""

import re
from pathlib import PurePosixPath
from urllib.parse import unquote, urlsplit

SYSTEMS = ("linux", "macos", "windows", "android")
ARCHES = ("x64", "arm64", "universal", "any", "other")
ENVIRONMENTS = {
    f"{engine}-{platform}": (platform.split("-")[0], platform.split("-")[1], engine)
    for engine, targets in {
        "vllm": ["linux-x64", "linux-arm64"],
        "vllmcache": ["linux-x64", "linux-arm64"],
        "sglangcache": ["linux-x64", "linux-arm64"],
        "sglang": ["linux-x64", "linux-arm64"],
        "cpu": ["linux-x64", "linux-arm64"],
        "paddle": ["linux-x64"],
        "olmicro": ["linux-x64"],
        "studio": ["linux-x64", "linux-arm64", "windows-x64", "macos-arm64"],
        "mlx": ["macos-arm64"],
        "speech": ["linux-x64", "linux-arm64", "macos-arm64", "windows-x64"],
    }.items()
    for platform in targets
}


def check_list(items, allowed, field):
    if (
        not isinstance(items, list)
        or not items
        or any(not isinstance(item, str) or item not in allowed for item in items)
        or len(items) != len(set(items))
    ):
        raise ValueError(f"unknown or repeated {field}")


def validate_hints(obj):
    if "systems" in obj:
        check_list(obj["systems"], SYSTEMS, "operating system")
    if "arches" in obj:
        check_list(obj["arches"], ARCHES, "architecture")
    if "tags" in obj:
        tags = obj["tags"]
        if (
            not isinstance(tags, list)
            or not tags
            or any(
                not isinstance(x, str)
                or not re.fullmatch(r"[a-z0-9][a-z0-9+.-]*:[a-z0-9][a-z0-9+.-]*", x)
                or x.split(":")[0]
                in ("os", "arch", "format", "section", "kind", "lock")
                for x in tags
            )
            or len(set(tags)) != len(tags)
        ):
            raise ValueError("invalid or reserved asset tag")


def extension(path):
    name = path.name.lower()
    for suffix in (
        "tar.gz",
        "tar.bz2",
        "tar.xz",
        "tar.zst",
        "jsonl.gz",
        "json.gz",
        "jsonl.zst",
    ):
        if name.endswith("." + suffix):
            return suffix
    ext = path.suffix.lstrip(".").lower()
    if name.startswith(("license", "notice", "readme", "copying")):
        return ext if ext in ("md", "txt", "rst") else "text"
    if name.startswith(("llamafile-", "whisperfile-", "koboldcpp-")):
        return "executable"
    return ext if re.fullmatch(r"[a-z0-9]{1,15}", ext) else "other"


def purpose(group, f, fmt):
    name = PurePosixPath(f["path"]).name.lower()
    if name.startswith(("license", "notice", "copying")):
        return "license"
    if name.startswith("readme") or fmt in ("rst", "md"):
        return "guide"
    if name == "publisher.json":
        return "publisher-key"
    if fmt == "whl":
        return "wheel"
    if (
        "tokenizer" in name
        or name.startswith(("vocab", "merges", "special_tokens"))
        or fmt == "tiktoken"
    ):
        return "tokenizer"
    if (
        name.startswith("mmproj")
        or "vision-encoder" in name
        or name.endswith("-vision.gguf")
    ):
        return "projector"
    if fmt in ("iso", "wsl"):
        return "os-image"
    if fmt in ("gguf", "safetensors", "pdiparams") or (
        fmt == "bin" and group["section"] in ("models", "weights")
    ):
        return "weights"
    if fmt in ("py", "sh") or group["id"] in ("source", "engine-source", "dwarfstar"):
        return "source"
    if fmt in ("json", "yaml", "yml", "jinja", "toml") or name.startswith("config"):
        return "metadata"
    if group["section"] == "tools":
        return "software"
    return {"papers": "research", "reference": "reference", "learning": "dataset"}.get(
        group["section"], "support"
    )


def wheel_targets(f):
    """Check exact release pins and gross platform mismatches without importing a wheel."""
    basename = PurePosixPath(f["path"]).name
    if unquote(urlsplit(f["url"]).path.rsplit("/", 1)[-1]) != basename:
        raise ValueError("wheel name differs from its source URL")
    pieces = basename.removesuffix(".whl").split("-")
    if len(pieces) not in (5, 6):
        raise ValueError("invalid wheel filename")
    distribution = re.sub("[-_.]+", "-", pieces[0].lower())
    if f["name"] != distribution + "==" + pieces[1]:
        raise ValueError("wheel pin differs from its filename")
    python, abi, platform = pieces[-3:]
    if not any(
        tag in ("py3", "cp312")
        or (tag.startswith("py3") and tag[3:].isdigit() and int(tag[3:]) <= 12)
        or (
            tag.startswith("cp3")
            and tag[3:].isdigit()
            and int(tag[3:]) <= 12
            and abi == "abi3"
        )
        for tag in python.split(".")
    ):
        raise ValueError("wheel does not target Python 3.12")
    allowed = {
        ("windows", "x64"): r"win_amd64",
        ("linux", "x64"): r"(manylinux[\d_]+|linux)_x86_64",
        ("linux", "arm64"): r"(manylinux[\d_]+|linux)_aarch64",
        ("macos", "arm64"): r"macosx_\d+_\d+_(arm64|universal2)",
    }
    env = [ENVIRONMENTS[name] for name in f["locks"]]
    for system, arch, _ in env:
        if platform != "any" and not any(
            re.fullmatch(allowed[system, arch], tag) for tag in platform.split(".")
        ):
            raise ValueError("wheel filename does not match environment platform")
    return env


def annotate(group, f):
    """A shared asset always survives an OS filter. Multi-target bytes count once."""
    validate_hints(f)
    systems = f.pop("systems", group.get("systems", []))
    arches = f.pop("arches", group.get("arches", ["any"]))
    tags = set(group.get("tags", [])) | set(f.pop("tags", []))
    source = group["sources"][f["source"]]
    for recipe in group.get("serving", []):
        if f["source"] != recipe["source"]:
            continue
        tags.add("setup:" + recipe["status"])
        for profile in recipe["profiles"]:
            device = profile["device"]
            tags.add("hardware:" + device)
            if device in ("rtxpro", "gb10", "b200", "b300"):
                tags.add("hardware:blackwell")
            if device == "strix":
                tags.add("hardware:rocm")
    for route in source.get("torrents", []):
        tags.add("source:" + route["provider"])
        tags.add("source:torrent")
    if "cid" in f:
        tags.add("source:ipfs")
    if f.get("mirrors"):
        tags.add("source:mirror")
        if any(urlsplit(m).hostname == "modelscope.cn" for m in f["mirrors"]):
            tags.add("source:modelscope")
    if "locks" in f:
        check_list(f["locks"], ENVIRONMENTS, "wheel environment")
        if (
            group["section"] != "tools"
            or not re.fullmatch(r"[a-z0-9-]+/wheels/[A-Za-z0-9_+.-]+\.whl", f["path"])
            or not re.fullmatch(
                r"[a-z0-9][a-z0-9._-]*==[a-zA-Z0-9][a-zA-Z0-9.+!_-]*", f.get("name", "")
            )
        ):
            raise ValueError("expected an exact package pin on a wheel")
        env = wheel_targets(f)
        systems, arches = {e[0] for e in env}, {e[1] for e in env}
        for _, _, engine in env:
            engine = engine.removesuffix("cache")
            tags.add(
                "engine:"
                + {
                    "studio": "transformers",
                    "cpu": "transformers",
                    "speech": "qwen-tts",
                    "paddle": "paddleocr",
                    "olmicro": "transformers",
                }.get(engine, engine)
            )
        if any(
            e[2].removesuffix("cache") in ("vllm", "sglang")
            or (e[0] == "linux" and e[2] in ("studio", "speech"))
            for e in env
        ):
            tags.add("hardware:cuda")
        if any(e[0] == "macos" for e in env):
            tags.add("hardware:metal")
        if any(e[2] in ("cpu", "paddle", "olmicro") or e[0] == "windows" for e in env):
            tags.add("hardware:cpu")
    path = PurePosixPath(f["path"])
    fmt = extension(path)
    tags.update(
        [
            "format:" + fmt,
            "kind:" + purpose(group, f, fmt),
            "section:" + group["section"],
        ]
    )
    tags.update("arch:" + x for x in arches)
    tags.update("os:" + x for x in (systems or ["all"]))
    f["tags"] = sorted(tags)
    return tuple(s for s in SYSTEMS if s in systems)


def enrich(group):
    validate_hints(group)
    records = {}
    lock_packages = set()
    for f in group["files"]:
        systems = annotate(group, f)
        for lock in f.get("locks", []):
            key = lock, f["name"].split("==")[0]
            if key in lock_packages:
                raise ValueError(f"two wheels for {key}")
            lock_packages.add(key)
        entry = records.setdefault(
            systems,
            {
                "systems": list(systems),
                "bytes": 0,
                "count": 0,
                "tags": set(),
                "sources": set(),
            },
        )
        entry["bytes"] += f["size"]
        entry["count"] += 1
        entry["tags"].update(f["tags"])
        entry["sources"].add(f["source"])
        # Counts for the active OS selection, including per-source coverage in mixed collections.
        route = entry.setdefault("routes", {}).setdefault(
            str(f["source"]), {"count": 0, "bytes": 0, "mirrors": 0, "mirrorBytes": 0, "ipfs": 0}
        )
        route["count"] += 1
        route["bytes"] += f["size"]
        if f.get("mirrors"):
            route["mirrors"] += 1
            route["mirrorBytes"] += f["size"]
        if f.get("cid"):
            route["ipfs"] += 1
    for entry in records.values():
        entry["tags"] = sorted(entry["tags"])
        entry["sources"] = sorted(entry["sources"])
    group.pop("systems", None)
    group.pop("arches", None)
    group["tags"] = sorted({tag for entry in records.values() for tag in entry["tags"]})
    return [records[key] for key in sorted(records)]
