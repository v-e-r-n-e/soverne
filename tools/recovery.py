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
        """Sovereign recovery pack

1. Extract this entire ZIP. Keep the files together.
2. Open START.html in a browser. This copy can browse the full catalog
   and save a plan with the network turned off. The other pages are
   guide.html, sources.html and downloads.html.
3. In release, verify the ZIP and extract the builder for your machine.
   The matching program SHA-256 is in downloads.html and release.json.
   The source ZIP includes vendored Go code for offline rebuilds.
4. Put your plan next to that program as sovereign-plan.json and point
   the program at the folder that contains Library. To verify a copy,
   run sovereign verify --dir "/path/to/that/folder" using that plan.
   Use ./sovereign on Linux and macOS or .\\sovereign.exe on Windows.
5. You still need the library files. Back them up separately from this
   recovery kit. Fetch contacts the upstream publishers. Verification,
   backup and restore work with no network. Use the full build for papers.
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
        "pack.js",
        "fonts/plex-OFL.txt",
        "fonts/saira-OFL.txt",
    ):
        add(name, public / name)
    for f in sorted(downloads.iterdir()):
        if f.suffix != ".zip":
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
                '<div id="recovery" class="note">This recovery pack includes the program ZIPs and source in the release folder. Extract one into a separate folder and place your plan beside it.</div>',
                html,
                flags=re.DOTALL,
            )
            html = html.replace(
                'The <a href="/#builder">picker</a> gives you one ZIP with your plan inside. For a manual setup, get a program and a plan below.',
                'The <a href="/#builder">offline picker</a> saves a plan. Choose its companion program below.',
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
                .replace("Get downloader", "Save plan")
                .replace(
                    "Try <span data-trial>843 MB</span> first",
                    "Plan a <span data-trial>843 MB</span> trial",
                )
            )
            html = html.replace(
                "Download the ZIP for your computer and extract it onto your drive.",
                "Save the plan and extract the correct builder ZIP from the release folder. Keep both together on the drive.",
            )
            html = html.replace(
                "The picker builds your plan in your browser.",
                "This offline picker builds a plan in your browser. A shared link opens the public website.",
            )
            html = html.replace("<title>Sovereign —", "<title>Offline • Sovereign —")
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
        + config["release"]["compact"]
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
