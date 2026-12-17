"""Optional maintainer import of publisher metadata into editable collection JSON.

Run in a separate metadata workspace. See DEVELOPMENT.md for the input layout.
The regular compiler and the builder never need this step.
"""

import argparse
import collections
import json
import re
from pathlib import Path
from urllib.parse import quote, urlsplit

from catalog import compile_catalog, report
from kiwix import plan

if not __debug__:
    raise SystemExit("Publisher checks require Python assertions. Run without -O.")
GROUPS = {}
H = {}
for p in Path("meta/hf").glob("*.json"):
    d = json.loads(p.read_bytes())
    d["kind"] = p.name.split("--")[0]
    H[d["id"]] = d
L, X, U = 1, 2, 3
tools, local, ref, papers, data, vault = (
    "tools",
    "models",
    "reference",
    "papers",
    "learning",
    "weights",
)


def group(id, tier, section, title, note, use, trial=False):
    assert id not in GROUPS and re.fullmatch("[a-z][a-z0-9-]+", id)
    d = dict(
        id=id,
        tier=tier,
        section=section,
        title=title,
        note=note,
        use=use,
        trial=trial,
        sources=[],
        files=[],
    )
    GROUPS[id] = d
    return d


def add(g, path, url, size, digest, src, *, name="", mirror=None):
    target = g["id"] + "/" + path
    if src not in g["sources"]:
        g["sources"].append(src)
    f = dict(path=target, url=url, size=size, sha256=digest, source=g["sources"].index(src))
    if name:
        f["name"] = name
    if mirror:
        f["mirrors"] = mirror
    g["files"].append(f)


def source(name, url, rights, version=""):
    return dict(name=name, url=url, rights=rights, version=version)


def hf(g, repo, choose=None, rights=None):
    d = H[repo]
    assert d["gated"] is False and not d["private"] and not d.get("disabled")
    prefix = "https://huggingface.co/" + ("datasets/" if d["kind"] == "datasets" else "") + repo
    url = prefix + "/resolve/" + d["sha"] + "/"
    label = rights or (d.get("cardData") or {}).get("license") or "See source terms"
    if isinstance(label, list):
        label = ", ".join(label)
    if label == "other":
        label = "Publisher terms"
    src = source(repo, prefix + "/tree/" + d["sha"], label, d["sha"])
    has_safe = any(f["rfilename"].endswith(".safetensors") for f in d["siblings"])
    keep = 0
    for f in d["siblings"]:
        n = f["rfilename"]
        if n.startswith(".") or "/." in n or n.endswith((".DS_Store", ".lock")):
            continue
        if choose and not choose(n):
            continue
        if has_safe and (n.startswith("pytorch_model") or n.startswith(("onnx/", "openvino/"))):
            continue
        if repo.startswith("openai/gpt-oss") and n.startswith(("metal/", "original/")):
            continue
        if n.endswith((".log", ".gguf_file")):
            continue
        digest = (f.get("lfs") or {}).get("sha256")
        if not digest:
            cached = Path("sha") / f["blobId"]
            digest = cached.read_text().strip() if cached.is_file() else "git:" + f["blobId"]
        add(g, repo.split("/")[1] + "/" + n, url + quote(n, safe="/"), f["size"], digest, src)
        keep += 1
    assert keep, repo


def gg(g, repo, *suffix, rights=None):
    def pick(n):
        return n.upper().startswith(
            (
                "README",
                "LICENSE",
                "NOTICE",
                "USAGE_POLICY",
                "COPYING",
                "MODEL_CARD",
                "CONFIG.JSON",
                "PARAMS",
            )
        ) or (not n.startswith(("mtp-", "eagle3-")) and n.endswith(suffix))

    hf(g, repo, pick, rights)
    for s in suffix:
        assert any(f["path"].endswith(s) for f in g["files"]), (repo, s)


def github(g, code, folder, pattern, rights, index=0):
    a = json.loads(Path("meta/soft/" + code + ".json").read_text())
    d = a[index] if isinstance(a, list) else a
    src = source(folder, d["html_url"], rights, d["tag_name"])
    keep = 0
    for f in d["assets"]:
        n = f["name"]
        if not re.fullmatch(pattern, n):
            continue
        dgt = f["digest"]
        assert dgt.startswith("sha256:"), n
        add(g, folder + "/" + n, f["browser_download_url"], f["size"], dgt[7:], src)
        keep += 1
    assert keep, (code, pattern)


def more(g, name, orig, license):
    a = json.loads(Path("more/" + name + ".json").read_text())
    add(g, a["name"], a["url"], a["size"], a["sha256"], source(name, orig, license))


def reader(g, n):
    for f in json.loads(Path("meta/soft/kiwix-bins.json").read_text()):
        if re.fullmatch(n, f["name"]):
            add(
                g,
                "kiwix/" + f["name"],
                f["url"],
                f["size"],
                f["sha256"],
                source(
                    "Kiwix readers",
                    "https://get.kiwix.org/en/solutions/applications/kiwix-reader/",
                    "Kiwix project licenses",
                ),
            )


g = group(
    "runners",
    L,
    tools,
    "llama.cpp",
    "Run GGUF models on a CPU. Includes Apple silicon, Windows and Ubuntu builds for x64 and ARM64.",
    "Extract the matching archive on your computer. Run llama-server with a local model and a loopback address.",
    True,
)
github(
    g,
    "llamas",
    "llama.cpp",
    r"llama-b\d+-bin-(ubuntu-(x64|arm64)|macos-arm64|win-cpu-(x64|arm64))\.(tar\.gz|zip)",
    "MIT",
)
g = group(
    "readers",
    L,
    tools,
    "Kiwix readers",
    "Open ZIM archives and search them without an internet connection.",
    "Use Kiwix for macOS or the Windows or Linux command line. Graphical desktop builds are in Additional readers.",
    True,
)
reader(g, "kiwix-(tools_.*|macos_.*)")
g = group(
    "first",
    L,
    local,
    "Qwen3 · 0.6B",
    "A 639 MB model to test your CPU. Check that local inference works before relying on a larger model.",
    "Q8_0 GGUF. Use a short context and try a simple question with /no_think. Expect mistakes.",
    True,
)
gg(g, "Qwen/Qwen3-0.6B-GGUF", "Q8_0.gguf")
g = group(
    "paper-sample",
    L,
    papers,
    "arXiv sample",
    "A small collection of papers with titles, abstracts and extracted TeX. Try offline search first.",
    "Use the included papers command to search titles or export text. Check the paper’s version and license before reuse.",
    True,
)
ARX = "secemp9/arxiv-complete"
hf(
    g,
    ARX,
    lambda n: n in ("README.md", "LICENSE") or n.startswith("sample/"),
    "Per paper and version",
)
g = group(
    "reader-apps",
    L,
    tools,
    "Additional readers",
    "Kiwix Desktop for Windows and Linux, plus an Android reader.",
    "Open the .zim files directly. Some Linux systems need FUSE for AppImage. Review the Android package before installing.",
)
reader(g, "(org\\.kiwix.*|kiwix-desktop.*)")
g = group(
    "portable",
    L,
    tools,
    "Portable inference",
    "Llamafile and whisperfile offer another way to use compatible local models.",
    "Check model support and operating system restrictions on your own hardware before going offline.",
)
github(
    g,
    "llamafile",
    "llamafile",
    r"(llamafile|whisperfile)-[\d.]+",
    "Apache-2.0 and bundled components",
)
g = group(
    "acceleration",
    L,
    tools,
    "GPU runtimes",
    "Vulkan and CUDA builds of llama.cpp with matching CUDA runtime packages for common x64 PCs.",
    "Choose a build for your driver. Keep your working GPU drivers separately. CPU inference remains available.",
)
github(
    g,
    "llamas",
    "llama.cpp",
    r"(cudart-)?llama(-b\d+)?-bin-(win|ubuntu)-(vulkan|cuda-12\.[48])-x64\.(tar\.gz|zip)",
    "MIT and GPU runtime terms",
)
g = group(
    "speech-tools",
    L,
    tools,
    "whisper.cpp",
    "Turn recordings into text on Windows and Linux.",
    "Extract whisper-cli and use a compatible Whisper model from the Speech recognition collection.",
)
github(
    g,
    "whispers",
    "whisper.cpp",
    r"whisper-bin-(x64|win-cpu-arm64|ubuntu-arm64|ubuntu-x64)\.(tar\.gz|zip)",
    "MIT",
    1,
)
g = group(
    "sql",
    L,
    tools,
    "DuckDB",
    "Query local Parquet and JSON files from macOS, Windows or Linux.",
    "Keep the CLI next to the archive. Use read_parquet to select the columns you need. The paper command is independent of DuckDB.",
)
github(
    g,
    "duckdb",
    "DuckDB",
    r"duckdb-cli-((linux-(amd64|arm64)|osx-universal)\.tar\.gz|windows-(amd64|arm64)\.zip)",
    "MIT",
)
g = group(
    "workbench",
    L,
    tools,
    "Python and file tools",
    "Standalone Python, uv, 7-Zip, Pandoc and ripgrep for common computers.",
    "Extract on a native filesystem. Save local copies of any Python wheels your own projects need before disconnecting.",
)
arch = r"(x86_64|aarch64)-(unknown-linux-gnu|apple-darwin|pc-windows-msvc)"
github(
    g,
    "wheels",
    "python",
    r"cpython-3\.12\.[0-9]+\+[0-9]+-" + arch + r"-install_only\.tar\.gz",
    "PSF and included licenses",
)
github(g, "uv", "uv", "uv-" + arch + r"\.(tar\.gz|zip)", "Apache-2.0 or MIT")
github(
    g,
    "7zip",
    "7zip",
    r"7z\d+-(linux-(arm64|x64)|mac|x64|arm64)\.(tar\.xz|exe)",
    "LGPL and included licenses",
)
github(
    g,
    "pandoc",
    "pandoc",
    r"pandoc-[\d.]+-(linux-(amd64|arm64)|(x86_64|arm64)-macOS|windows-x86_64)\.(tar\.gz|zip)",
    "GPL-2.0+",
)
github(
    g,
    "ripgrep",
    "ripgrep",
    r"ripgrep-[\d.]+-(x86_64|aarch64)-(unknown-linux-(gnu|musl)|apple-darwin|pc-windows-msvc)\.(tar\.gz|zip)",
    "MIT or Unlicense",
)
g = group(
    "boot",
    L,
    tools,
    "Debian recovery media",
    "Debian 13.8 for x86-64 PCs. A live Xfce environment and the first installer DVD.",
    "Check Debian’s signed checksums and test a separate boot USB on your hardware. Writing an image to the archive disk would erase it.",
)
for n in ["debian-live-13.8.0-amd64-xfce.iso", "debian-13.8.0-amd64-DVD-1.iso"]:
    more(g, n, "https://www.debian.org/CD/verify", "Debian component licenses")
g = group(
    "source",
    L,
    tools,
    "Source and training recipes",
    "Snapshots of llama.cpp, whisper.cpp, OLMo-core, Open Instruct and PEFT.",
    "Use the project READMEs as build and adaptation references. Save compilers, drivers and package caches for your system separately.",
)
for n, r in [
    ("llama.cpp-b13435", "ggml-org/llama.cpp"),
    ("whisper.cpp-b5907", "ggml-org/whisper.cpp"),
    ("olmo-core", "allenai/OLMo-core"),
    ("open-instruct", "allenai/open-instruct"),
    ("peft", "huggingface/peft"),
]:
    more(g, n + ".tar.gz", "https://github.com/" + r, "See bundled license")

RUN = "Use llama.cpp with one GGUF at a time. Budget memory above the file size for context, the runtime and your OS. Check architecture support first."


def small(id, tier, title, note, repo, *files, use=RUN, rights=None):
    gg(group(id, tier, local, title, note, use), repo, *files, rights=rights)


small(
    "qwen4b",
    L,
    "Qwen3 · 4B",
    "A practical starting point for everyday writing and short questions. Q4_K_M.",
    "Qwen/Qwen3-4B-GGUF",
    "Q4_K_M.gguf",
)
small(
    "granite",
    L,
    "Granite 4.0 Micro",
    "A second small model family for short instructions and document work.",
    "ibm-granite/granite-4.0-micro-GGUF",
    "micro-Q4_K_M.gguf",
    "micro-Q4_K_M.sig",
)
small(
    "coder",
    L,
    "Qwen2.5 Coder · 7B",
    "Local code completion and explanations. One compact Q4_K_M file.",
    "Qwen/Qwen2.5-Coder-7B-Instruct-GGUF",
    "q4_k_m.gguf",
)
small(
    "gemma",
    L,
    "Gemma 4 · E4B",
    "A compact multimodal model with its own Q8 projector for image inputs.",
    "ggml-org/gemma-4-E4B-it-GGUF",
    "it-Q4_0.gguf",
    "mmproj-gemma-4-E4B-it-Q8_0.gguf",
    use="Use the Q4_0 model for text. Add the matching mmproj file with --mmproj for images in a supported runtime.",
)
small(
    "translation",
    L,
    "Hy-MT2 · 1.8B",
    "Dedicated text translation in a small Q4_K_M file. Includes publisher examples.",
    "tencent/Hy-MT2-1.8B-GGUF",
    "Q4_K_M.gguf",
    use="Follow the publisher’s prompt format and specify a target language. Check technical translations against a dictionary.",
)
small(
    "vision",
    L,
    "Qwen3 VL · 8B",
    "Interpret diagrams and screenshots with a matching Q8 vision projector.",
    "Qwen/Qwen3-VL-8B-Instruct-GGUF",
    "Q4_K_M.gguf",
    "mmproj-Qwen3VL-8B-Instruct-Q8_0.gguf",
    use="Pass the Q4_K_M model and its own --mmproj file to a supported llama.cpp build. Compare output with the image.",
)
small(
    "ocr",
    L,
    "Granite Docling",
    "Extract document structure from page images with a 258M model and projector.",
    "ggml-org/granite-docling-258M-GGUF",
    "Q8_0.gguf",
    use="Use the Q8_0 model and its matching projector with the prompt specified by the model card. Preserve the original page.",
)
small(
    "twenty",
    L,
    "gpt-oss · 20B",
    "A larger reasoning option in MXFP4. Most useful on computers with more available memory.",
    "ggml-org/gpt-oss-20b-GGUF",
    "20b-MXFP4.gguf",
    use="Use a runtime with Harmony chat formatting. Check memory with a short context and increase gradually.",
)
g = group(
    "retrieval",
    L,
    local,
    "Embeddings and reranking",
    "Qwen3 Embedding and Reranker, both 0.6B. Find passages, then order the most relevant ones.",
    "The embedding model uses GGUF. The reranker requires a compatible Transformers environment. Your documents and indexes stay separate.",
)
gg(g, "Qwen/Qwen3-Embedding-0.6B-GGUF", "Q8_0.gguf")
hf(g, "Qwen/Qwen3-Reranker-0.6B")
g = group(
    "whisper",
    L,
    local,
    "Speech recognition",
    "Whisper base and a quantized large-v3-turbo for transcribing audio at different speeds.",
    "Pair with whisper.cpp. Start with a short 16 kHz mono WAV and ggml-base.bin.",
)
gg(g, "ggerganov/whisper.cpp", "ggml-base.bin", "ggml-large-v3-turbo-q5_0.bin")


def snapshot(id, tier, section, title, note, use, *repos):
    g = group(id, tier, section, title, note, use)
    for r in repos:
        hf(g, r)
    return g


snapshot(
    "olmo",
    L,
    data,
    "OLMo 3 · 7B, base to instruct",
    "Original base and instruction-tuned checkpoints with the Dolci instruction, preference and reinforcement datasets.",
    "Study how a model changes after training. Start with a small, rights-cleared subset for an adapter. Use the separate source collection for recipes.",
    "allenai/Olmo-3-1025-7B",
    "allenai/Olmo-3-7B-Instruct",
    "allenai/Dolci-Instruct-SFT",
    "allenai/Dolci-Instruct-DPO",
    "allenai/Dolci-Instruct-RL",
)
snapshot(
    "evals",
    L,
    data,
    "Evaluation sets",
    "IFEval, GSM8K, HumanEval, ARC, MMMLU and SciFact with relevance labels.",
    "Keep evaluation separate from tuning. Compare local models on the same questions. Treat generated code as untrusted and review before execution.",
    "google/IFEval",
    "openai/gsm8k",
    "openai/openai_humaneval",
    "allenai/ai2_arc",
    "openai/MMMLU",
    "BeIR/scifact",
    "BeIR/scifact-qrels",
)
snapshot(
    "training",
    L,
    data,
    "Small training sets",
    "OpenCoder instruction stages, SmolTalk and Tülu examples for study or adaptation.",
    "Review each source license, data quality and provenance before training. Sample first. Keep a separate holdout.",
    "OpenCoder-LLM/opc-sft-stage1",
    "OpenCoder-LLM/opc-sft-stage2",
    "HuggingFaceTB/smol-smoltalk",
    "allenai/tulu-3-sft-mixture",
)
snapshot(
    "micro",
    L,
    data,
    "OLMicro · 275M",
    "A small base checkpoint for learning how inference and fine-tuning work.",
    "Pair with a tested environment before you disconnect. This snapshot excludes training history and optimizer states.",
    "allenai/olmicro-275m-base",
)

ZIM = "Open the ZIM file with Kiwix. Search titles first. Full-text search and embedded media vary by edition."
LANGS = dict(
    zip(
        "ar bg bn ca cs de el es fa fi fr he hi hu id it ja ko ms nl no pl pt ro ru sr sv ta th tr uk ur vi zh".split(),
        "Arabic Bulgarian Bengali Catalan Czech German Greek Spanish Persian Finnish French Hebrew Hindi Hungarian Indonesian Italian Japanese Korean Malay Dutch Norwegian Polish Portuguese Romanian Russian Serbian Swedish Tamil Thai Turkish Ukrainian Urdu Vietnamese Chinese".split(),
    )
)
ZIMS = {
    "paperback": (
        L,
        "Python pocket manual",
        "A small offline DevDocs edition. Look up “dictionary” to test your reader.",
    ),
    "encyclopedia": (
        L,
        "Wikipedia and dictionaries",
        "English Wikipedia, Wiktionary, Wikibooks and Wikiversity. The broadest starting point for direct answers.",
    ),
    "repair": (
        L,
        "Repair and practical skills",
        "iFixit repair manuals, appropriate technology, gardening, energy and preparedness references.",
    ),
    "atlas": (
        L,
        "Maps and travel",
        "An offline map archive and English Wikivoyage. Check local detail before travel. Live conditions and turn-by-turn routing are outside this collection.",
    ),
    "schools": (
        L,
        "Open textbooks",
        "LibreTexts, Milne, Open Textbook Library and PhET simulations across school and university subjects.",
    ),
    "softwaredocs": (
        L,
        "Programming manuals",
        "MDN, Python, Linux man pages, algorithms, data structures and common language references.",
    ),
    "stack": (
        L,
        "Troubleshooting",
        "Stack Overflow, Ask Ubuntu, Super User, Server Fault and practical Stack Exchange sites for electronics, engineering and repairs.",
    ),
    "library": (
        L,
        "Project Gutenberg",
        "An English digital bookshelf for long-form reading. Check public-domain status for your country.",
    ),
    "khan": (
        L,
        "Khan Academy",
        "An English course collection with video lessons. This is an older archived edition.",
    ),
    "history": (
        X,
        "Primary sources and mathematics",
        "Wikisource, history, philosophy, music theory, mathematical proofs and the Stacks project.",
    ),
    "health": (
        X,
        "Health reference",
        "Archived MedlinePlus and MDWiki. Static background reading can be outdated. Consult current professional advice for care.",
    ),
    "otherstack": (
        X,
        "Specialist questions",
        "Mathematics, physics, computing, statistics, travel and other specialist Stack Exchange communities.",
    ),
    "allmanuals": (
        X,
        "Extended developer docs",
        "The remaining DevDocs editions, including less common tools, languages and frameworks.",
    ),
    "lectures": (
        X,
        "Lectures and simulations",
        "Multilingual TED and PhET archives, plus Crash Course and NCERT audio. Some PhET content overlaps with the English edition.",
    ),
    "worldwiki": (
        X,
        "More Wikipedia editions",
        "Additional Wikipedia languages in the catalog over roughly 50 MB each. See the files for the complete selection.",
    ),
}
books = collections.defaultdict(list)
for b in plan():
    books[b["group"]].append(b)
for k, l in LANGS.items():
    if "wiki-" + k not in books:
        continue
    ZIMS["wiki-" + k] = (
        X,
        l + " reference",
        "Wikipedia in "
        + l
        + " with available companion editions of Wiktionary, Wikibooks, Wikivoyage and Wikisource.",
    )
assert books.keys() == ZIMS.keys(), books.keys() ^ ZIMS.keys()
for id, (tier, title, note) in ZIMS.items():
    g = group(id, tier, ref, title, note, ZIM, id == "paperback")
    for b in sorted(books[id], key=lambda x: x["file"]):
        pin = json.loads((Path("meta/kiwix/pins") / (b["file"] + ".json")).read_bytes())
        u = pin["url"]
        assert u.endswith("/" + b["file"])
        base = "https://download.kiwix.org" + urlsplit(u).path
        src = source(
            "Kiwix / " + b["folder"],
            "https://download.kiwix.org/zim/" + b["folder"] + "/",
            "Terms vary by work",
        )
        add(
            g,
            b["file"],
            u,
            pin["size"],
            pin["sha256"],
            src,
            name=b["title"],
            mirror=[base] if base != u else [],
        )

g = group(
    "paper-index",
    L,
    papers,
    "arXiv index",
    "Titles, abstracts and metadata for 3.15 million research papers. Search this even when you leave out the PDFs.",
    "Use the papers command or DuckDB. A title hit does not guarantee a matching full text or PDF.",
)
hf(g, ARX, lambda n: n.startswith("metadata/") or n == "SHA256SUMS", "Per paper and version")
g = group(
    "paper-text",
    X,
    papers,
    "arXiv text",
    "Extracted TeX for about 2.86 million papers. A smaller way to keep equations and methods.",
    "Export one paper by ID as a .txt file. Formatting and extraction quality vary. Treat TeX as untrusted text.",
)
hf(g, ARX, lambda n: n.startswith("paper_text/"), "Per paper and version")
g = group(
    "paper-pdf",
    U,
    papers,
    "arXiv PDFs",
    "Rendered papers with figures and page layout. Covers about 3.13 million papers across 1,886 Parquet files.",
    "Choose the index too. Find a title, then extract a PDF by ID. A snapshot may omit papers or contain older versions. Rights vary by paper and version.",
)
hf(g, ARX, lambda n: n.startswith("pdf/"), "Per paper and version")

small(
    "qwen27",
    X,
    "Qwen3.8 · 27B",
    "Unsloth’s workstation quantization with a separate vision projector.",
    "unsloth/Qwen3.8-27B-GGUF",
    "UD-Q4_K_M.gguf",
    "mmproj-F16.gguf",
)
small(
    "gemma31",
    X,
    "Gemma 4 · 31B",
    "A second larger model for general work. Unsloth Q4_K_M with vision projector.",
    "unsloth/gemma-4-31B-it-GGUF",
    "it-Q4_K_M.gguf",
    "mmproj-F16.gguf",
)
small(
    "coding-next",
    X,
    "Qwen3 Coder Next",
    "A larger code model for a high-memory workstation. One Q4_K_M conversion.",
    "unsloth/Qwen3-Coder-Next-GGUF",
    "Next-Q4_K_M.gguf",
)
small(
    "oss120",
    X,
    "gpt-oss · 120B",
    "MXFP4 for high-memory systems. Keep the smaller 20B version for more ordinary hardware.",
    "ggml-org/gpt-oss-120b-GGUF",
    "120b-MXFP4.gguf",
)
small(
    "glm-ocr",
    X,
    "GLM OCR",
    "An alternative OCR model for tables, formulas and text with a matching image projector.",
    "ggml-org/GLM-OCR-GGUF",
    "Q8_0.gguf",
    rights="See GLM-OCR terms",
)
small(
    "translate7",
    X,
    "Hy-MT2 · 7B",
    "A higher-capacity translation model for longer documents and language work.",
    "tencent/Hy-MT2-7B-GGUF",
    "Q4_K_M.gguf",
)
small(
    "asr",
    X,
    "Qwen3 ASR · 0.6B",
    "An alternate speech model in Q8 format with its audio projector.",
    "ggml-org/Qwen3-ASR-0.6B-GGUF",
    "Q8_0.gguf",
)
ADAPT = "Inspect the data card, provenance and licenses before use. Filter for your task and rights. Keep a held-out set to evaluate any change."
snapshot(
    "olmo-steps",
    X,
    data,
    "OLMo 3 · training stages",
    "Intermediate instruction tuning and preference optimization checkpoints, plus the Think 7B weights and its three training stages of data.",
    "Pair with OLMo 3 base and instruct. Use the stages to compare behavior and design a small experiment.",
    "allenai/Olmo-3-7B-Instruct-SFT",
    "allenai/Olmo-3-7B-Instruct-DPO",
    "allenai/Olmo-3-7B-Think",
    "allenai/Dolci-Think-SFT-7B",
    "allenai/Dolci-Think-DPO-7B",
    "allenai/Dolci-Think-RL-7B",
)
snapshot(
    "olmo32",
    X,
    data,
    "OLMo · 32B",
    "OLMo 3 base and OLMo 3.1 Think checkpoints for larger research systems.",
    "Keep the matching tokenizers and configurations with their respective models. These are full checkpoints.",
    "allenai/Olmo-3-1125-32B",
    "allenai/Olmo-3.1-32B-Think",
)
snapshot(
    "reasoning",
    X,
    data,
    "Math and code reasoning",
    "NVIDIA OpenMathReasoning and OpenCodeReasoning, plus OpenR1 Math for comparison.",
    ADAPT,
    "nvidia/OpenMathReasoning",
    "nvidia/OpenCodeReasoning-2",
    "open-r1/OpenR1-Math-220k",
)
snapshot(
    "code-data",
    X,
    data,
    "Code examples and tasks",
    "OpenCoder’s FineWeb code subset and DeepMind Code Contests. Local examples to inspect alongside programming manuals.",
    ADAPT,
    "OpenCoder-LLM/opc-fineweb-code-corpus",
    "deepmind/code_contests",
)
snapshot(
    "common-pile",
    X,
    data,
    "Common Pile · Comma",
    "The Comma v0.1 training mixture. A compressed corpus drawn from open-licensed and public-domain sources, with source-specific terms.",
    ADAPT,
    "common-pile/comma_v0.1_training_dataset",
)
snapshot(
    "edu",
    X,
    data,
    "FinePDFs Edu",
    "A multilingual selection of extracted educational text in Parquet. Includes text extracted from documents.",
    "Query subsets with DuckDB. Scores are automated and source rights vary. Inspect both before any training use.",
    "HuggingFaceFW/finepdfs-edu",
)
ORIGINAL = "Keep the source card, tokenizer and configs together. Rehearse with a compatible runtime and your own dependency cache. Downloaded code is never executed by Sovereign."
HEAVY = "Preservation copy for a server or future hardware. Check the publisher’s memory, runtime and license requirements. Disk space alone cannot run it."


def weights(id, tier, title, note, *repos, heavy=False):
    snapshot(id, tier, vault, title, note, HEAVY if heavy else ORIGINAL, *repos)


weights(
    "qwen-original",
    X,
    "Qwen · general models",
    "Qwen3.5 4B and 9B base models, plus Qwen3.8 27B and Qwen4 35B for conversion or adaptation.",
    "Qwen/Qwen3.5-4B-Base",
    "Qwen/Qwen3.5-9B-Base",
    "Qwen/Qwen3.8-27B",
    "Qwen/Qwen4-35B-A3B",
)
weights(
    "gemma-original",
    X,
    "Gemma 4 · original weights",
    "Google’s E4B, 26B A4B and 31B instruction models. Keep one source format for future conversion.",
    "google/gemma-4-E4B-it",
    "google/gemma-4-26B-A4B-it",
    "google/gemma-4-31B-it",
)
weights(
    "openai-original",
    X,
    "gpt-oss · original weights",
    "OpenAI 20B and 120B Transformers-format snapshots. Includes chat templates and usage policies.",
    "openai/gpt-oss-20b",
    "openai/gpt-oss-120b",
)
weights(
    "coding-original",
    X,
    "Coding checkpoints",
    "Qwen3 Coder Next base and tuned checkpoints plus Devstral Small 2.",
    "Qwen/Qwen3-Coder-Next-Base",
    "Qwen/Qwen3-Coder-Next",
    "mistralai/Devstral-Small-2-24B-Instruct-2512",
)
weights(
    "search-original",
    X,
    "Retrieval checkpoints",
    "Qwen3 Embedding and Reranker 8B checkpoints for building a local search stack.",
    "Qwen/Qwen3-Embedding-8B",
    "Qwen/Qwen3-Reranker-8B",
)
weights(
    "document-original",
    X,
    "Document models",
    "Preserve several architectures for document layout and OCR. Includes PaddleOCR, olmOCR, Docling and GLM-OCR.",
    "PaddlePaddle/PP-DocLayoutV3",
    "PaddlePaddle/PaddleOCR-VL-1.6",
    "allenai/olmOCR-2-7B-1025",
    "ibm-granite/granite-docling-258M",
    "zai-org/GLM-OCR",
)
weights(
    "sound-original",
    X,
    "Speech and voice",
    "Whisper, Cohere Transcribe, Qwen3 ASR and a Qwen3 speech synthesis model.",
    "openai/whisper-large-v3-turbo",
    "CohereLabs/cohere-transcribe-2.0",
    "Qwen/Qwen3-ASR-1.7B",
    "Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice",
)
weights(
    "visual-original",
    X,
    "Image tools",
    "Qwen Image and Image Edit, plus FLUX.2 Klein 4B for future creative work on compatible systems.",
    "Qwen/Qwen-Image-2512",
    "Qwen/Qwen-Image-Edit-2511",
    "black-forest-labs/FLUX.2-klein-4B",
)
for id, t, title, note, repo in [
    (
        "ds-flash",
        X,
        "DeepSeek V4.1 Flash",
        "The December 1214 release. A recent mixture-of-experts checkpoint.",
        "deepseek-ai/DeepSeek-V4.1-Flash-1214",
    ),
    (
        "ds-pro",
        X,
        "DeepSeek V4 Pro",
        "The 0813 release for higher-capacity systems.",
        "deepseek-ai/DeepSeek-V4-Pro-0813",
    ),
    (
        "glm-flash",
        X,
        "GLM 5.3 Flash",
        "A second large model family in the smaller Flash edition.",
        "zai-org/GLM-5.3-Flash",
    ),
    (
        "ergo",
        U,
        "Amazon Ergo",
        "A separate publisher and model family for long-term preservation.",
        "Amazon-FMR/Ergo",
    ),
    (
        "mistral",
        X,
        "Mistral Small 4",
        "The 119B March release from Mistral.",
        "mistralai/Mistral-Small-4-119B-2603",
    ),
    (
        "mimo",
        X,
        "MiMo V2.6 Pro RL",
        "Xiaomi’s reinforcement learning checkpoint in its publisher format.",
        "XiaomiMiMo/MiMo-V2.6-Pro-RL",
    ),
    (
        "ling",
        U,
        "Ling 3.2 Flash",
        "An additional mixture-of-experts family from inclusionAI.",
        "inclusionAI/Ling-3.2-flash",
    ),
    (
        "glm",
        U,
        "GLM 5.3",
        "The full-size release alongside the smaller Flash option.",
        "zai-org/GLM-5.3",
    ),
    (
        "kimi",
        U,
        "Kimi K3.1 Pro",
        "Moonshot’s large Pro checkpoint, retained in the source layout.",
        "moonshotai/Kimi-K3.1-Pro",
    ),
    (
        "mistral-large",
        U,
        "Mistral Large 4",
        "The 1T parameter model for distributed or future use.",
        "mistralai/Mistral-Large-4-1T-A52B",
    ),
    (
        "nemotron",
        U,
        "Nemotron 3 Ultra",
        "NVIDIA’s BF16 release of the 550B model.",
        "nvidia/NVIDIA-Nemotron-3-Ultra-550B-A55B-BF16",
    ),
    (
        "hunyuan",
        U,
        "Hy4 Flash",
        "Tencent’s more compact release with its own tokenizer and configuration.",
        "tencent/Hy4-flash",
    ),
]:
    weights(id, t, title, note, repo, heavy=True)


snapshot(
    "loc",
    L,
    ref,
    "Library of Congress",
    "Over 130,000 digitized English books in the Common Pile collection. OCR text can contain errors.",
    "Use DuckDB to query the compressed JSON Lines. Check the edition and jurisdiction before reusing any work.",
    "common-pile/library_of_congress",
)


def export_collections(out):
    unresolved = {
        f["sha256"]: f
        for group in GROUPS.values()
        for f in group["files"]
        if f["sha256"].startswith("git:")
    }
    if unresolved:
        path = out.parent / "unresolved.json"
        path.write_text(json.dumps(list(unresolved.values())), encoding="utf-8")
        raise SystemExit(f"Check {len(unresolved)} Git blobs with verify_small.py {path}")

    # Never overwrite hand-edited manifests or put draft files into the active edition.
    out.mkdir(parents=True, exist_ok=False)
    for key, group in GROUPS.items():
        records = books.get(key, [])
        if records:
            group["keywords"] = " ".join(
                sorted({b["title"] for b in records} | {b["name"] for b in records})
            )
        group["files"].sort(key=lambda f: (f["size"] >= 5_000_000, f["path"]))
        entry = {
            k: group[k]
            for k in ("id", "title", "section", "tier", "trial", "note", "use", "keywords")
            if k in group
        }
        entry["sources"] = [dict(sorted(s.items())) for s in group["sources"]]
        entry["files"] = [dict(sorted(f.items())) for f in group["files"]]
        (out / (key + ".json")).write_text(
            json.dumps(entry, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
        )
    _, index = compile_catalog(out)
    report(index)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    export_collections(parser.parse_args().output)
