"""Local integrity checks. These tests never fetch an artifact or contact peers."""

import copy
import hashlib
import json
import unittest

import catalog
import check_torrents


class AlternateSources(unittest.TestCase):
    def setUp(self):
        self.group = json.loads((catalog.ROOT / "collections/first.json").read_bytes())

    def test_cid(self):
        f = copy.deepcopy(self.group["files"][0])
        catalog.validate_cid(f)
        f["sha256"] = "0" * 64
        with self.assertRaisesRegex(ValueError, "raw CID"):
            catalog.validate_cid(f)
        for cid in ("https://example.org", "b" + "a" * 58, "b", None):
            with self.subTest(cid=cid), self.assertRaises(ValueError):
                catalog.validate_cid(dict(f, cid=cid))

    def test_torrent_metadata(self):
        src = self.group["sources"][0]
        files = self.group["files"]
        catalog.validate_torrents(src, files)
        for key, bad in [
            ("url", "https://example.org/extra"),
            ("name", "name&tr=tracker"),
            ("name", "../../file"),
            ("provider", "unreviewed"),
            ("v2", "0" * 64),
            ("v1", "x" * 40),
            ("bytes", sum(f["size"] for f in files) - 1),
            ("files", True),
            ("files", len(files) - 1),
        ]:
            changed = copy.deepcopy(src)
            changed["torrents"][0][key] = bad
            with self.subTest(key=key, bad=bad), self.assertRaises(ValueError):
                catalog.validate_torrents(changed, files)
        for routes in ([], src["torrents"] * 2):
            with self.assertRaises(ValueError):
                catalog.validate_torrents(dict(src, torrents=routes), files)

    def test_profile_and_reference(self):
        row = self.group["serving"][0]
        catalog.validate_recipe(row)
        for key, bad in [
            ("count", 33), ("memory", 0), ("host", True),
            ("device", "unknown"), ("systems", ["other"]),
        ]:
            changed = copy.deepcopy(row)
            changed["profiles"][0][key] = bad
            with self.subTest(key=key), self.assertRaises(ValueError):
                catalog.validate_recipe(changed)
        for key, bad in [
            ("command", "a" * 8193),
            ("references", ["https://github.com@other.invalid/docs"]),
            ("references", ["http://github.com/"]),
            ("profiles", []),
            ("bySystem", {"unknown": ["runners"]}),
        ]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                catalog.validate_recipe(dict(row, **{key: bad}))

    def test_piece_layers(self):
        # Three 32 KiB pieces require padding with the parent of two
        # empty 16 KiB leaves at the piece layer, not an all-zero parent.
        h = lambda data: hashlib.sha256(data).digest()
        a, b, c = (h(bytes([i])) for i in range(3))
        root = h(h(a + b) + h(c + h(bytes(64))))
        doc = {b"info": {b"piece length": 32768}, b"piece layers": {root: a + b + c}}
        files = {"example": {b"length": 65537, b"pieces root": root}}
        check_torrents.check_layers(doc, files)
        for layer in (a + b, b + a + c, a + b + c + bytes(32)):
            doc[b"piece layers"][root] = layer
            with self.assertRaises(ValueError):
                check_torrents.check_layers(doc, files)

    def test_unsafe_mirror_revision(self):
        f = self.group["files"][0]
        catalog.validate(copy.deepcopy(self.group), "first", set(), set(), set())
        f["mirrors"] = ["https://modelscope.cn/models/owner/model/resolve/main/file"]
        with self.assertRaisesRegex(ValueError, "pin"):
            catalog.validate(self.group, "first", set(), set(), set())
