"""Run Sovereign's local checks or build the whole project in a separate directory."""

import argparse
import gzip
import hashlib
import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import catalog

ROOT = catalog.ROOT


def run(*args, cwd=ROOT):
    print("+", *args, flush=True)
    subprocess.run(args, cwd=cwd, check=True)


def verify_release(output):
    """Confirm all shipped archives, metadata and executable digests, for both builds."""
    recorded = json.loads((ROOT / "docs/release.json").read_bytes())
    release = output / "release/public/releases" / recorded["version"]
    sums = (ROOT / "docs/SHA256SUMS.txt").read_text(encoding="utf-8")
    if (release / "SHA256SUMS.txt").read_text(encoding="utf-8") != sums:
        raise ValueError("the release differs from the published checksums")
    for line in sums.splitlines():
        digest, name = line.split("  ", 1)
        if (
            Path(name).name != name
            or hashlib.sha256((release / name).read_bytes()).hexdigest() != digest
        ):
            raise ValueError(f"release checksum mismatch for {name}")
    if json.loads((release / "release.json").read_bytes()) != recorded:
        raise ValueError("stale release.json")
    for binary in recorded["binaries"] + recorded["compact"]:
        key = binary["id"]
        build = ("compact-" if binary in recorded["compact"] else "") + key
        file = "sovereign.exe" if key.startswith("windows") else "sovereign"
        if (
            hashlib.sha256((output / "bin" / build / file).read_bytes()).hexdigest()
            != binary["digest"]
        ):
            raise ValueError(f"executable checksum mismatch for {key}")
    print(
        "Verified all published archives, executable digests, plans and release metadata."
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--build",
        type=Path,
        help="build all six targets and the website outside the checkout",
    )
    parser.add_argument(
        "--web-only", action="store_true", help="reuse an existing --build directory"
    )
    parser.add_argument(
        "--browser",
        action="store_true",
        help="run browser and offline tests on the local site",
    )
    parser.add_argument(
        "--compare",
        action="store_true",
        help="require exact agreement with the published release",
    )
    parser.add_argument(
        "--race", action="store_true", help="use Go's race detector (requires cgo)"
    )
    args = parser.parse_args()
    if (args.browser or args.web_only or args.compare) and not args.build:
        parser.error("--browser, --web-only and --compare need --build DIRECTORY")
    if args.compare and args.web_only:
        parser.error("--compare needs a clean build")
    if args.build:
        dest = args.build.expanduser().resolve()
        if dest == ROOT or ROOT in dest.parents:
            parser.error("use an output directory outside the checkout")
        if args.web_only:
            if not (dest / "release/public/releases").is_dir():
                parser.error("first run --build without --web-only")
        elif dest.exists() and any(dest.iterdir()):
            parser.error("choose an empty directory for --build")
    os.environ.update({"GOWORK": "off", "GOTOOLCHAIN": "local"})
    py = [sys.executable, "-B"]
    run(*py, "-m", "unittest", "discover", "-s", "tools", "-p", "test_*.py")
    run(*py, "tools/catalog.py", "--check")
    run(*py, "tools/catalog.py", "--review")
    if not args.web_only:
        run("go", "mod", "download")
        run("go", "mod", "verify")
        for tags in ([], ["-tags", "compact"]):
            run("go", "vet", *tags, "./...")
            run(
                "go",
                "test",
                "-count=1",
                *tags,
                *(["-race"] if args.race else []),
                "./...",
            )
    if not args.build:
        return
    import release

    pins = dest / "pins"
    data, index = catalog.compile_catalog(ROOT / "collections")
    pins.mkdir(parents=True, exist_ok=True)
    (pins / "catalog.json").write_bytes(data)
    (pins / "index.json").write_bytes(index)
    # Use the original gzip stream so cross-platform builds embed identical bytes.
    if gzip.decompress((ROOT / "catalog.json.gz").read_bytes()) != data:
        raise ValueError("stale gzip catalog")
    shutil.copyfile(ROOT / "catalog.json.gz", pins / "catalog.json.gz")
    release.make(dest, pins, ROOT / "art", args.web_only)
    if args.compare:
        verify_release(dest)
    if args.browser:
        for test in ["test_browser.cjs", "test_kit.cjs"]:
            run("node", ROOT / "tools" / test, cwd=dest)
    print("Serve only", dest / "release/public")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
