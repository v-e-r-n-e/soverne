"""Assemble a small portable site. The browser adds the verified releases on demand."""

import base64
import json
import re


def recovery(public, downloads, config, pages, pack, sha, fmt):
    bundle = public / "recovery" / "core.zip"
    bundle.parent.mkdir(exist_ok=True)
    files = []

    def add(name, body):
        files.append((name, body.encode() if isinstance(body, str) else body, 0o644))

    add(
        "READ FIRST.txt",
        """Soverne recovery pack

1. Extract this entire ZIP. Keep the files together.
2. Open START.html in a browser. This copy can browse the full catalog
   and save a plan with the network turned off. The other pages are
   guide.html, setups.html, sources.html and downloads.html.
3. In release, choose the program for your computer. Verify its SHA-256
   against downloads.html and release.json. Copy it to your drive as
   soverne on macOS or Linux or soverne.exe on Windows. On macOS and
   Linux, use chmod +x ./soverne after verification if needed.
   The source ZIP includes vendored Go code for offline rebuilds.
4. Put your plan next to that program as soverne-plan.json and point
   the program at the folder that contains Library. To verify a copy,
   run soverne verify --dir "/path/to/that/folder" using that plan.
   Use ./soverne on Linux and macOS or .\\soverne.exe on Windows.
5. You still need the library files. Back them up separately from this
   recovery kit. Fetch contacts the upstream publishers. Verification,
   backup and restore work with no network. You can search saved papers offline.
""",
    )

    # Browsers can block file:// font requests. Inline the typefaces locally.
    def font(m):
        path = public / "fonts" / m[1]
        encoded = base64.b64encode(path.read_bytes()).decode()
        return "url(data:font/woff2;base64," + encoded + ")"

    css = re.sub(
        r"url\(/fonts/([a-zA-Z0-9.-]+\.woff2)\)",
        font,
        (public / "style.css").read_text(),
    )
    add("style.css", css)
    for name in (
        "mark.svg",
        "drive-1.webp",
        "drive-8.webp",
        "drive-24.webp",
        "app.js",
        "setups.js",
        "pack.js",
        "fonts/plex-OFL.txt",
        "fonts/saira-OFL.txt",
    ):
        add(name, public / name)
    for f in sorted(downloads.iterdir()):
        if not f.name.startswith("soverne-"):
            add("release/" + f.name, f)
    inline = (
        (downloads / "catalog.json")
        .read_text()
        .replace("<", "\\u003c")
        .replace(">", "\\u003e")
    )
    base_url = "/releases/" + config["release"]["version"] + "/"
    for name, html in pages.items():
        if name == "404":
            continue
        if name == "downloads":
            html = re.sub(
                "<!--kit-start-->.*?<!--kit-end-->",
                '<div id="recovery" class="note">The release folder holds the downloader for each platform and the source. Copy the program to a separate folder and place your plan beside it.</div>',
                html,
                flags=re.DOTALL,
            )
        if name == "home":
            html = html.replace(
                'id="config" type="application/json">{',
                'id="config" type="application/json">{"offline":true,',
            )
            html = html.replace(
                "</body>",
                '<script type="application/json" id="offline-data">'
                + inline
                + "</script></body>",
            )
            html = (
                html.replace("Save a recovery pack", "Browse the recovery pack")
                .replace("Review files", "Save plan")
                .replace(
                    "See <span data-trial>843 MB</span> trial",
                    "Plan a <span data-trial>843 MB</span> trial",
                )
                .replace("Open publisher links directly or save the list for your download manager.",
                         "Save a plan and put it next to the program from the release folder.")
            )
            html = html.replace(
                "The picker builds your plan in your browser.",
                "This offline picker builds a plan in your browser. A shared link opens the public website.",
            )
            html = html.replace("<title>Soverne —", "<title>Offline • Soverne —")
        html = re.sub(
            r'<link rel="(preload|canonical)"[^>]*>|<meta (property="og:|name="twitter:)[^>]*>',
            "",
            html,
        )
        html = re.sub(r"\?v=[a-f0-9]{12}", "", html)
        html = html.replace('href="' + base_url, 'href="release/')
        for src, dest in [
            ("/sources/", "sources.html"),
            ("/guide/", "guide.html"),
            ("/setups/", "setups.html"),
            ("/downloads/", "downloads.html"),
            ("/#", "START.html#"),
            ("/?size=", "START.html?size="),
            ('/"', 'START.html"'),
        ]:
            html = html.replace('href="' + src, 'href="' + dest)
        html = html.replace('href="/', 'href="').replace('src="/', 'src="')
        assert "%%" not in html
        add("START.html" if name == "home" else name + ".html", html)
    pack(bundle, files)
    kit = {
        "url": "/recovery/core.zip",
        "sha256": sha(bundle),
        "version": config["release"]["version"],
        "add": config["release"]["binaries"]
        + [config["release"]["source"]],
    }
    page = (
        pages["downloads"]
        .replace("%%KITCONFIG%%", json.dumps(kit, separators=(",", ":")))
        .replace(
            "%%KITBYTES%%",
            fmt(bundle.stat().st_size + sum(f["size"] for f in kit["add"])),
        )
    )
    assert "%%" not in page
    (public / "downloads/index.html").write_text(page)
    print("Recovery essentials", bundle.stat().st_size, "bytes")
