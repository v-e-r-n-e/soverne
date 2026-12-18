"""Offline tests for the collection contribution path."""

import copy
import gzip
import hashlib
import io
import json
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

import assets
import catalog


class ManifestChecks(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name) / "collections"
        self.proposals = self.base.parent / "proposals"
        self.proposals.mkdir()
        self.base.mkdir()
        self.entry = json.loads(
            (catalog.ROOT / "collections/paperback.json").read_bytes()
        )
        self.write(self.entry, self.base)

    def write(self, record, folder):
        (folder / (record["id"] + ".json")).write_text(
            json.dumps(record, ensure_ascii=False), encoding="utf-8"
        )

    def check_bad(self, record):
        self.write(record, self.base)
        with self.assertRaisesRegex(ValueError, "paperback.json"):
            catalog.compile_catalog(self.base)

    def test_source_files_match_published_catalog(self):
        data, index = catalog.compile_catalog(catalog.ROOT / "collections")
        self.assertEqual(
            data, gzip.decompress((catalog.ROOT / "catalog.json.gz").read_bytes())
        )
        self.assertEqual(hashlib.sha256(data).hexdigest(), json.loads(index)["sha256"])
        self.assertTrue(all("files" not in g for g in json.loads(index)["groups"]))

    def test_assets_and_target_subtotals(self):
        data, index = catalog.compile_catalog(catalog.ROOT / "collections")
        summary = {g["id"]: g for g in json.loads(index)["groups"]}
        locks = {k: set() for k in assets.ENVIRONMENTS}
        for g in json.loads(data)["groups"]:
            variants = summary[g["id"]]["variants"]
            self.assertEqual(g["bytes"], sum(v["bytes"] for v in variants))
            self.assertEqual(g["count"], sum(v["count"] for v in variants))
            records = {tuple(v["systems"]): v for v in variants}
            grouped = {k: [] for k in records}
            for f in g["files"]:
                tags = {t.split(":", 1)[0] for t in f["tags"]}
                self.assertTrue(
                    {"kind", "format", "arch", "os", "section"} <= tags, f["path"]
                )
                oses = tuple(o for o in assets.SYSTEMS if "os:" + o in f["tags"])
                self.assertEqual(not oses, "os:all" in f["tags"])
                grouped[oses].append(f)
                if f.get("locks"):
                    self.assertIn("kind:wheel", f["tags"])
                    for lock in f["locks"]:
                        os, arch, engine = assets.ENVIRONMENTS[lock]
                        self.assertIn(os, oses)
                        self.assertIn("arch:" + arch, f["tags"])
                        name = f["name"].split("==")[0]
                        self.assertNotIn(name, locks[lock])
                        locks[lock].add(name)
            for key, items in grouped.items():
                self.assertEqual(records[key]["bytes"], sum(f["size"] for f in items))
                self.assertEqual(records[key]["count"], len(items))
                self.assertEqual(
                    set(records[key]["sources"]), {f["source"] for f in items}
                )
            if g["section"] in ("weights", "models"):
                self.assertEqual(
                    {m["source"] for m in g["serving"]}, set(range(len(g["sources"])))
                )
        anchors = {
            "vllm": "vllm",
            "sglang": "sglang",
            "mlx": "mlx-lm",
            "cpu": "torch",
            "paddle": "paddlepaddle",
            "olmicro": "torch",
            "studio": "peft",
            "speech": "qwen-tts",
        }
        for lock, packages in locks.items():
            engine = assets.ENVIRONMENTS[lock][2]
            if engine.endswith("cache"):
                self.assertIn("flashinfer-cubin", packages)
                self.assertIn("flashinfer-jit-cache", packages)
                self.assertIn("flashinfer-python", locks[lock.replace("cache-", "-")])
            else:
                self.assertIn(anchors[engine], packages)
                if engine == "paddle":
                    self.assertTrue({"paddleocr", "paddlex"} <= packages)
                else:
                    self.assertIn("transformers", packages)

    def test_reject_mismatched_wheels(self):
        g = json.loads((catalog.ROOT / "collections/serve-python.json").read_bytes())
        f = next(
            f
            for f in g["files"]
            if f["path"].endswith("_x86_64.whl") and "linux" in f["path"]
        )
        assets.wheel_targets(f)
        for changes in [
            {"name": "wrong==1"},
            {"locks": ["mlx-macos-arm64"]},
            {"url": "https://github.com/example/other.whl"},
        ]:
            with self.assertRaisesRegex(ValueError, "wheel"):
                assets.wheel_targets(dict(f, **changes))

    def test_file_and_mirror_controls(self):
        for key, bad in [
            ("url", "http://github.com/example"),
            ("url", "https://example.invalid/models"),
            ("url", "https://user@github.com/example"),
            ("url", "https://github.com/example?temporary=123"),
            ("url", "https://github.com/%2E%2E/other"),
            ("url", "https://huggingface.co/owner/repo/resolve/main/model.gguf"),
            ("mirrors", ["http://download.kiwix.org/zim/example"]),
            ("mirrors", [self.entry["files"][0]["url"]]),
            ("mirrors", "https://github.com/test"),
            ("path", "../out"),
            ("path", "paperback/foo/../out"),
            ("path", "paperback/./out"),
            ("path", "paperback/aux.txt"),
            ("path", "paperback/bad\\dir"),
            ("path", "paperback/foo "),
            ("path", "paperback/file.PART"),
            ("path", "paperback/file.part.sov"),
            ("path", "paperback/file.part/child"),
            ("path", "paperback/test\u202e.txt"),
            ("source", -1),
            ("source", True),
            ("source", 999),
            ("size", False),
            ("size", 0),
            ("size", -1),
            ("size", 12.3),
            ("systems", []),
            ("systems", ["linux", "linux"]),
            ("systems", ["mac"]),
            ("arches", ["invalid"]),
            ("tags", ["kind:software"]),
            ("tags", ["hardware:nvidia", "hardware:nvidia"]),
            ("tags", ["os:windows"]),
            ("locks", ["invalid"]),
            ("locks", ["cpu-linux-arm64"]),
            ("sha256", "not-a-hash"),
        ]:
            with self.subTest(key=key, bad=bad):
                entry = copy.deepcopy(self.entry)
                entry["files"][0][key] = bad
                self.check_bad(entry)

    def test_collision_in_both_directions(self):
        for first, second in [
            ("a", "A"),
            ("ab", "ab/file"),
            ("ab/file", "ab"),
            ("é", "e\u0301"),
        ]:
            with self.subTest(first=first, second=second):
                entry = copy.deepcopy(self.entry)
                item = entry["files"][0]
                item["path"] = "paperback/" + first
                entry["files"].append(
                    dict(
                        item,
                        path="paperback/" + second,
                        url="https://github.com/example",
                        mirrors=[],
                    )
                )
                self.check_bad(entry)

    def test_reject_ambiguous_input(self):
        for key, bad in [
            ("tier", 0),
            ("tier", 2),
            ("trial", 1),
            ("section", "unlisted"),
            ("command", "do something"),
            ("sources", []),
            ("files", []),
            ("title", ""),
            ("note", "\u202e"),
        ]:
            with self.subTest(key=key):
                self.check_bad(dict(self.entry, **{key: bad}))
        self.check_bad(
            dict(self.entry, sources=[dict(self.entry["sources"][0], rights="")])
        )
        with self.assertRaisesRegex(ValueError, "duplicate JSON key"):
            json.loads('{"tier":1,"tier":3}', object_pairs_hook=catalog.unique_object)

    def test_trial_budget(self):
        record = copy.deepcopy(self.entry)
        record["files"][0]["size"] = 10**9
        self.write(record, self.base)
        with self.assertRaisesRegex(ValueError, "under 1 GB"):
            catalog.compile_catalog(self.base)

    def test_tier_budget(self):
        extra = copy.deepcopy(self.entry)
        extra.update(id="more", trial=False)
        extra["files"][0].update(
            path="more/books",
            size=10**12 - 1,
            url="https://github.com/example",
            mirrors=[],
        )
        self.write(extra, self.proposals)
        with self.assertRaisesRegex(ValueError, "large exceeds"):
            catalog.compile_catalog(self.base, self.proposals)

    def test_proposal_does_not_change_shipped_plan(self):
        before = catalog.compile_catalog(self.base)
        record = copy.deepcopy(self.entry)
        record["files"][0]["size"] += 25
        self.write(record, self.proposals)
        out = io.StringIO()
        with redirect_stdout(out):
            catalog.review(self.base, self.proposals)
        self.assertEqual(out.getvalue().count("+25 bytes"), 4)
        self.assertEqual(before, catalog.compile_catalog(self.base))
        self.assertNotEqual(before, catalog.compile_catalog(self.base, self.proposals))


if __name__ == "__main__":
    unittest.main()
