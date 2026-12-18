"""Build a public release into a separate workspace. Requires the pinned catalog and original Blender renders."""

import argparse
import gzip
import hashlib
import json
import os
import re
import shutil
import subprocess
import zipfile
from html import escape
from pathlib import Path

from recovery import recovery

if not __debug__:
    raise SystemExit("Release checks require Python assertions. Run without -O.")
ROOT = Path(__file__).resolve().parents[1]
VERSION = re.search(r'const version\s*=\s*"([^"]+)"', (ROOT / "main.go").read_text())[1]
SYSTEMS = {
    "darwin-arm64": "macOS · Apple silicon",
    "darwin-amd64": "macOS · Intel",
    "windows-amd64": "Windows · x64",
    "windows-arm64": "Windows · ARM64",
    "linux-amd64": "Linux · x64",
    "linux-arm64": "Linux · ARM64",
}
LABELS = ["trial", "large", "extra-large", "ultra"]
STAMP = (2026, 12, 18, 0, 0, 0)


def sha(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def fmt(n):
    if n > 10**12:
        return f"{n / 1e12:.2f} TB"
    if n >= 10**11:
        return f"{n / 1e9:.0f} GB"
    if n > 10**9:
        return f"{n / 1e9:.1f} GB"
    if n > 10**8:
        return f"{n / 1e6:.0f} MB"
    return f"{n / 1e6:.2f} MB"


def elapsed(n, megabits):
    minutes = (8 * n + megabits * 60_000_000 - 1) // (megabits * 60_000_000)
    hours, mins = divmod(minutes, 60)
    days, hrs = divmod(hours, 24)
    return f"{days} d {hrs} h" if days else f"{hours} h {mins} m"


def pack(zpath, items):
    with zipfile.ZipFile(
        zpath, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9
    ) as z:
        for name, file, mode in items:
            info = zipfile.ZipInfo(name, STAMP)
            info.create_system = 3
            info.external_attr = (mode | 0o100000) << 16
            body = file if isinstance(file, bytes) else file.read_bytes()
            z.writestr(info, body, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    with zipfile.ZipFile(zpath, "r") as z:
        assert z.testzip() is None
    assert zpath.stat().st_size < 24 * 1024 * 1024


def make(work, pins, art, only_web):
    if work == ROOT or ROOT in work.parents:
        raise ValueError("Use a separate directory for release outputs.")
    stage = work / "compile"
    stage.mkdir(parents=True, exist_ok=True)
    release = work / "release"
    public = release / "public"
    downloads = public / "releases" / VERSION
    downloads.mkdir(parents=True, exist_ok=True)
    url = "/releases/" + VERSION + "/"
    shutil.copyfile(ROOT / "wrangler.jsonc", release / "wrangler.jsonc")
    cfg = json.loads((pins / "index.json").read_text())
    catalog = json.loads((pins / "catalog.json").read_bytes())
    assert sha(pins / "catalog.json") == cfg["sha256"]
    assert (
        gzip.decompress((pins / "catalog.json.gz").read_bytes())
        == (pins / "catalog.json").read_bytes()
    )
    for g in cfg["groups"]:
        assert g["id"] in {d["id"] for d in catalog["groups"]}
    sourcefile = "sovereign-source-" + VERSION + ".zip"
    sources = [p.name for p in sorted(ROOT.glob("*.go"))] + [
        "go.mod",
        "go.sum",
        "guide.html",
        "serving.html",
        "LICENSE",
        "README.md",
    ]

    def run(cmd, **env):
        subprocess.run(
            cmd,
            cwd=stage,
            check=True,
            env={
                **os.environ,
                "CGO_ENABLED": "0",
                "GOWORK": "off",
                "GOTOOLCHAIN": "local",
                "GOMAXPROCS": "8",
                **env,
            },
        )

    if not only_web:
        for name in sources:
            src = ROOT / "docs/BUILDER.md" if name == "README.md" else ROOT / name
            shutil.copyfile(src, stage / name)
        shutil.copyfile(pins / "catalog.json.gz", stage / "catalog.json.gz")
        run(["go", "mod", "verify"])
        run(["go", "mod", "vendor"])
        for tags in ([], ["-tags", "compact"]):
            run(["go", "test", "-count=1", "-trimpath", "-mod=vendor", *tags, "./..."])
            run(["go", "vet", "-mod=vendor", *tags, "./..."])
        deps = sorted(p for p in (stage / "vendor").rglob("*") if p.is_file())
        assert all(not p.is_symlink() for p in deps)
        notices = "Third-party licenses for the Sovereign program\n\n"
        for p in deps:
            if p.name.upper().startswith(("LICENSE", "COPYING", "NOTICE", "PATENTS")):
                notices += (
                    "== "
                    + p.relative_to(stage).as_posix()
                    + " ==\n\n"
                    + p.read_text(errors="replace")
                    + "\n\n"
                )
        assert notices.count("== vendor") >= 10
        (stage / "THIRD_PARTY_NOTICES.txt").write_text(notices)
        common = [
            (n, stage / n, 0o644) for n in ["README.md", "THIRD_PARTY_NOTICES.txt"]
        ]
        common.append(("LICENSE", stage / "LICENSE", 0o644))
        source = [
            (p, stage / p, 0o644)
            for p in sources + ["catalog.json.gz", "THIRD_PARTY_NOTICES.txt"]
        ]
        source += [(p.relative_to(stage).as_posix(), p, 0o644) for p in deps]
        pack(downloads / sourcefile, source)
        binaries, compact = [], []
        bindir = work / "bin"
        bindir.mkdir(exist_ok=True)

        def build_program(key, label, small):
            asset = ("compact-" if small else "") + key
            plat, arch = key.split("-")
            fname = "sovereign.exe" if plat == "windows" else "sovereign"
            target = bindir / asset / fname
            target.parent.mkdir(exist_ok=True)
            run(
                [
                    "go",
                    "build",
                    "-mod=vendor",
                    *(["-tags", "compact"] if small else []),
                    "-buildvcs=false",
                    "-trimpath",
                    "-ldflags=-s -w -buildid=",
                    "-o",
                    str(target),
                    ".",
                ],
                GOOS=plat,
                GOARCH=arch,
            )
            instruction = (
                """Sovereign • offline library | VERSION
FLAVOR

1. Extract the whole ZIP into a short, writable folder on the destination drive.
2. Match the program SHA-256 to https://sovereign.verne.sh/downloads/ before use.
3. Keep sovereign-plan.json beside the program. Plain ZIPs need a separate plan.
4. From this folder, in a terminal, run
   LAUNCH plan
   LAUNCH fetch
5. Check the actual destination before typing DOWNLOAD.
6. To pause, press Ctrl+C. Run the same fetch command to resume.
7. Open the START page in Library and run LAUNCH verify to check all files.
8. For a second verified copy, run LAUNCH backup --to "/path/on/another/drive".
   Restore from that copy with LAUNCH restore --from "/path/to/backup" --dir "/new/folder".
If you have no plan, append --profile trial to each command for a small test.

The ZIP contains no models. Downloads come directly from their publishers.
See README.md for other commands, current limitations and offline recovery.
https://sovereign.verne.sh/guide/
""".replace("VERSION", VERSION)
                .replace(
                    "FLAVOR",
                    "Compact uses system curl for HTTPS transfers. Paper search requires the full build."
                    if small
                    else "Full includes its own HTTPS client and the local paper reader.",
                )
                .replace(
                    "LAUNCH", ".\\sovereign.exe" if plat == "windows" else "./sovereign"
                )
            )
            z = downloads / ("sovereign-" + asset + ".zip")
            pack(
                z,
                [
                    (fname, target, 0o755),
                    ("OPEN FIRST.txt", instruction.encode(), 0o644),
                    *common,
                ],
            )
            (compact if small else binaries).append(
                {
                    "id": key,
                    "label": label,
                    "url": url + z.name,
                    "sha256": sha(z),
                    "size": z.stat().st_size,
                    "digest": sha(target),
                }
            )
            print(asset, fmt(z.stat().st_size), flush=True)

        for key, label in SYSTEMS.items():
            build_program(key, label, False)
            build_program(key, label, True)
        metadata = {
            "version": VERSION,
            "catalog": cfg["sha256"],
            "binaries": binaries,
            "compact": compact,
            "source": {
                "url": url + sourcefile,
                "sha256": sha(downloads / sourcefile),
                "size": (downloads / sourcefile).stat().st_size,
            },
        }
        (downloads / "release.json").write_text(
            json.dumps(metadata, indent=2, ensure_ascii=False) + "\n"
        )
    rel = json.loads((downloads / "release.json").read_bytes())
    assert rel["catalog"] == cfg["sha256"]
    cfg.update(release=rel, manifest=url + "catalog.json")
    shutil.copyfile(pins / "catalog.json", downloads / "catalog.json")
    cards, times = "", ""
    for i, profile in enumerate(LABELS):
        gs = [g for g in cfg["groups"] if (g["tier"] <= i if i else g["trial"])]
        plan = {"format": 1, "catalog": cfg["sha256"], "groups": [g["id"] for g in gs]}
        fn = profile + "-plan.json"
        if i:
            payload = sum(g["bytes"] for g in gs)
            times += (
                f'<tr><td><a href="/?size={profile}">{profile.replace("-", " ")}</a></td>'
                f"<td>{fmt(payload)}</td><td>{elapsed(payload, 100)}</td><td>{elapsed(payload, 1000)}</td></tr>"
            )
        (downloads / fn).write_text(json.dumps(plan, indent=2) + "\n")
        cards += f'<a class="plan-card" href="{url + fn}" download="sovereign-plan.json"><span>{profile.replace("-", " ")}</span><strong>{fmt(sum(g["bytes"] for g in gs))}</strong><small>Save plan ↓</small></a>\n'
    budget = ""
    for section, label in [
        ("weights", "Original weights"),
        ("papers", "Research papers"),
        ("reference", "Reference"),
        ("learning", "Training and tests"),
        ("models", "Local models"),
        ("tools", "Software"),
        ("all", "Download"),
        ("free", "Free space"),
    ]:
        budget += "<tr><td>" + label + "</td>"
        for i, capacity in enumerate([1, 8, 24], 1):
            size = sum(
                g["bytes"]
                for g in cfg["groups"]
                if g["tier"] <= i
                and (section in ("all", "free") or section == g["section"])
            )
            if section == "free":
                size = capacity * 10**12 - size
            budget += "<td>" + (fmt(size) if size else "—") + "</td>"
        budget += "</tr>"

    def download_rows(builds):
        return "".join(
            f'<tr><td><a href="{a["url"]}" download>{escape(a["label"])} ↓</a><small>{fmt(a["size"])}</small></td><td><code>{a["digest"]}</code></td></tr>\n'
            for a in builds
        )

    counts = sum(g["count"] for g in cfg["groups"])
    ultra_free = 24 * 10**12 - sum(g["bytes"] for g in cfg["groups"])
    files = [p for p in sorted(downloads.iterdir()) if p.name != "SHA256SUMS.txt"]
    (downloads / "SHA256SUMS.txt").write_text(
        "".join(sha(p) + "  " + p.name + "\n" for p in files)
    )
    web = ROOT / "web"
    for n in [
        "app.js",
        "style.css",
        "pack.js",
        "recovery.js",
        "mark.svg",
        "sitemap.xml",
        "robots.txt",
        "_headers",
    ]:
        shutil.copyfile(web / n, public / n)
    (public / "fonts").mkdir(exist_ok=True)
    for p in (web / "fonts").glob("*.woff2"):
        shutil.copyfile(p, public / "fonts" / p.name)
    for name in ("saira-OFL.txt", "plex-OFL.txt"):
        shutil.copyfile(ROOT / "docs" / name, public / "fonts" / name)
    for i in (1, 8, 24):
        n = f"drive-{i}.webp"
        shutil.copyfile(art / n, public / n)
    if (art / "cover.png").exists():
        shutil.copyfile(art / "cover.png", public / "cover.png")
    build = hashlib.sha256(
        "".join(
            sha(public / n) for n in ["style.css", "app.js", "pack.js", "recovery.js"]
        ).encode()
    ).hexdigest()[:12]
    home = (web / "index.html").read_text()
    encoded = (
        json.dumps(cfg, separators=(",", ":"), ensure_ascii=False)
        .replace("<", "\\u003c")
        .replace(">", "\\u003e")
    )
    (public / "index.html").write_text(
        home.replace("%%CONFIG%%", encoded)
        .replace("%%BUILD%%", build)
        .replace("%%EDITION%%", cfg["edition"])
        .replace("%%FREE%%", fmt(ultra_free))
        .replace("%%TOTAL%%", fmt(24 * 10**12 - ultra_free))
    )
    pages = {"home": (public / "index.html").read_text()}
    template = (web / "doc.html").read_text()
    for name, title, subtitle in [
        (
            "guide",
            "Field guide",
            "Run your library, check your hardware and rehearse a recovery with no network.",
        ),
        (
            "sources",
            "Sources and method",
            "How the archive was selected, sized, verified and licensed.",
        ),
        (
            "downloads",
            "Downloads",
            "Get standalone builders, plans, the catalog, checksums and vendored source code.",
        ),
        ("404", "Page not found", "This page is unavailable."),
    ]:
        if name == "404":
            body = '<h1>Page not found</h1><p>The page you requested is unavailable. <a href="/">Return to the library</a>.</p>'
            path = public / "404.html"
        else:
            body = (web / name / "index.html").read_text()
            path = public / name / "index.html"
            path.parent.mkdir(exist_ok=True)
        page = (
            template.replace("%%BODY%%", body)
            .replace("%%BUDGET%%", budget)
            .replace("%%TIMES%%", times)
            .replace("%%TOTAL%%", fmt(24 * 10**12 - ultra_free))
            .replace("%%BINARY%%", f"{(24 * 10**12 - ultra_free) / 2**40:.2f} TiB")
            .replace("%%TITLE%%", title)
            .replace("%%BUILD%%", build)
            .replace("%%DESCRIPTION%%", subtitle)
            .replace("%%SLUG%%", name)
            .replace("%%URL%%", url)
            .replace("%%ROWS%%", download_rows(rel["binaries"]))
            .replace("%%COMPACT%%", download_rows(rel["compact"]))
            .replace("%%SERVING%%", (ROOT / "serving.html").read_text())
            .replace("%%COUNT%%", f"{counts:,}")
            .replace("%%EDITION%%", cfg["edition"])
            .replace("%%COLLECTIONS%%", str(len(cfg["groups"])))
            .replace("%%FREE%%", fmt(ultra_free))
            .replace("%%PLANS%%", cards)
            .replace("%%SOURCE%%", rel["source"]["url"])
            .replace("%%SOURCEHASH%%", rel["source"]["sha256"])
            .replace("%%VERSION%%", VERSION)
            .replace("%%CATALOG%%", cfg["sha256"])
        )
        page = page.replace(
            'href="/' + name + '/"', 'href="/' + name + '/" aria-current="page"'
        )
        if name != "downloads":
            assert "%%" not in page
        pages[name] = page
        path.write_text(page)
    recovery(public, downloads, cfg, pages, pack, sha, fmt)
    print("Catalog", cfg["sha256"], "\nReady", public)


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    for k in ("work", "pins", "art"):
        args.add_argument(k, type=Path)
    args.add_argument("--web-only", action="store_true")
    a = args.parse_args()
    make(a.work.resolve(), a.pins.resolve(), a.art.resolve(), a.web_only)
