"""Select Kiwix editions and pin their full-file SHA-256 and exact byte lengths."""

import collections
import concurrent.futures
import json
import re
import sys
import time
import xml.etree.ElementTree as ET
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import Request, urlopen

ROOT = Path("meta/kiwix").resolve()


def books():
    by_name = {}
    for node in ET.parse(ROOT / "zims.xml").getroot():
        x = {k: v for k, v in node.attrib.items() if not k.startswith("favicon")}
        u = urlsplit(x["url"])
        if (
            u.scheme != "https"
            or u.hostname not in ("lb.download.kiwix.org", "download.kiwix.org")
            or not u.path.endswith(".zim.meta4")
        ):
            continue
        x.update(folder=u.path.split("/")[2], file=u.path.split("/")[-1][:-6])
        n = x["name"]
        if n not in by_name or int(x["size"]) > int(by_name[n]["size"]):
            by_name[n] = x
    return by_name


def plan():
    books0 = books()
    result = {}

    def take(g, *names):
        for n in names:
            if n not in books0:
                print("unlisted", n)
                continue
            if n in result:
                raise ValueError("duplicate " + n)
            result[n] = dict(books0[n], group=g)

    def e(g, text):
        take(g, *[i + "_en_all" for i in text.split()])

    take("paperback", "devdocs_en_python")
    e("encyclopedia", "wikipedia wiktionary wikibooks wikiversity")
    e("atlas", "maps wikivoyage")
    e("repair", "ifixit appropedia energypedia gardenology ready.gov")
    take(
        "repair",
        "zimgit-water_en",
        "zimgit-post-disaster_en",
        "zimgit-knots_en",
        "zimgit-food-preparation_en",
    )
    e("schools", "phet milneopentextbooks.org open-textbook-library")
    take("schools", *[n for n, x in books0.items() if x["folder"] == "libretexts"])
    e("library", "gutenberg")
    e("khan", "khanacademy")
    e(
        "softwaredocs",
        "developer.mozilla.org docs.python.org www.mankier.com opendatastructures.org jeffe.cs.illinois.edu htdp.org gobyexample.com",
    )
    take(
        "softwaredocs",
        *[
            "devdocs_en_" + n
            for n in (
                "rust c cpp javascript dom html css http sqlite bash git docker cmake go lua nginx php postgresql pandas latex"
            ).split()
        ],
    )
    e("stack", "stackoverflow.com askubuntu.com superuser.com serverfault.com")
    e(
        "stack",
        " ".join(
            x + ".stackexchange.com"
            for x in "unix raspberrypi electronics diy arduino woodworking bicycles engineering mechanics cooking gardening".split()
        ),
    )
    e(
        "otherstack",
        " ".join(
            x + ".stackexchange.com"
            for x in "android apple math astronomy stats physics earthscience blender cs cstheory datascience dba softwareengineering codereview devops gis graphicdesign robotics scicomp retrocomputing tex outdoors ham travel aviation english ell money academia linguistics music history law philosophy 3dprinting crafts".split()
        ),
    )
    take(
        "allmanuals",
        *[n for n, x in books0.items() if n not in result and x["folder"] == "devdocs"],
    )
    e(
        "history",
        "wikisource theworldfactbook internet-encyclopedia-philosophy apod.nasa.gov womenshistory.si.edu openmusictheory.com artofproblemsolving proofwiki.org stacks.math.columbia.edu",
    )
    e("lectures", "crashcourse ncert-audiobooks")
    take("lectures", "ted_mul_all", "phet_mul_all")
    e("health", "medlineplus.gov mdwiki")
    langs = "ar bg bn ca cs de el es fa fi fr he hi hu id it ja ko ms nl no pl pt ro ru sr sv ta th tr uk ur vi zh".split()
    langs = list(dict.fromkeys(langs))
    for lang in langs:
        for pref in ("wikipedia", "wiktionary", "wikibooks", "wikivoyage", "wikisource"):
            n = pref + "_" + lang + "_all"
            if n in books0:
                take("wiki-" + lang, n)
    for n, x in books0.items():
        if n in result:
            continue
        if re.fullmatch("wikipedia_[a-z-]+_all", n) and int(x["size"]) > 50000:
            take("worldwiki", n)
    return list(result.values())


def pin(d):
    dest = ROOT / "pins" / (d["file"] + ".json")
    if dest.exists():
        return
    xml = ROOT / "metas" / (d["file"] + ".meta4")
    for i in range(3):
        try:
            if xml.exists():
                header = xml.read_bytes()[:6500].decode()
            else:
                with urlopen(
                    Request(d["url"], headers={"User-Agent": "OfflineLibrary/1.0 catalog check"}),
                    timeout=22,
                ) as f:
                    header = f.read(6500).decode()
            assert 'name="' + d["file"] + '"' in header
            size = int(re.search(r"<size>(\d+)</size>", header)[1])
            digest = re.search(r'<hash type="sha-256">([a-f0-9]{64})</hash>', header)[1]
            assert abs(size - int(d["size"]) * 1024) < 1025
            dest.write_text(
                json.dumps(
                    {"file": d["file"], "size": size, "sha256": digest, "url": d["url"][:-6]}
                )
            )
            time.sleep(0.12)
            return
        except Exception as e:
            if i == 2:
                print("ERROR", d["file"], repr(e), flush=True)
                return
            time.sleep(1 + i * 3)


if __name__ == "__main__":
    allb = plan()
    (ROOT / "pins").mkdir(exist_ok=True)
    v = collections.Counter()
    num = collections.Counter()
    for x in allb:
        v[x["group"]] += int(x["size"]) * 1024
        num[x["group"]] += 1
    print("items", len(allb), round(sum(v.values()) / 1e9, 3))
    print({n: (num[n], round(b / 1e9, 3)) for n, b in v.items() if not n.startswith("wiki-")})
    if "--pin" in sys.argv:
        with concurrent.futures.ThreadPoolExecutor(3) as pool:
            list(pool.map(pin, allb))
