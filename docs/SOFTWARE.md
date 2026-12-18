# Software and hardware coverage

The three [presets](https://so.verne.sh/) are storage budgets. Pick the OSes you want to keep software for, then expand the models you want to run. Removing a platform excludes platform-specific files. The picker counts shared files once. The hardware dropdown filters the list on screen. You still choose which collections to keep.

All three sizes include serving software. The small trial is a separate functional sample. The [field guide](https://so.verne.sh/guide/#serving) has commands, and the downloader writes the same serving instructions into the local START page. For other libraries, desktop tools and deployment choices, see [related projects](COMPARISONS.md).

## Where to start

| Target | Collections to keep | What to prepare |
| --- | --- | --- |
| Desktop CPU | `first`, `runners` | Qwen3 0.6B Q8_0, llama.cpp and a 2,048-token first context. The trial was exercised on Linux x64. The Mac runtime targets Apple silicon. |
| Local chat alternatives | `ollama`, `gguf-tools`, `portable`, `routing` | Ollama, KoboldCpp, mistral.rs, llamafile and llama-swap. Prepare local imports and check extra storage used by model managers. |
| Apple silicon | `mlx-first`, `mlx-eight`, `mlx-thirty`, `mlx-app`, `serve-python`, `workbench` | Use MLX-LM or a prepared oMLX installation. Check macOS 15+, unified memory and the specific model. The 32B conversion starts in Extra large. |
| Linux NVIDIA | `qwen-native`, `qwen-native-8`, `serve-python`, `gpu-kernels`, `workbench`, `host-tools` | Start with the small original checkpoint. Choose vLLM or SGLang in a separate environment. Check your driver and toolkit before using CUDA. |
| Linux Blackwell | `flare`, one of `flare-rtx`, `flare-spark`, `flare-deepseek` | Match a signed core to a single RTX PRO 6000 Blackwell, one DGX Spark or a prepared three- or four-card RTX PRO deployment respectively. The last option starts in Ultra. Verify key ownership independently. |
| DwarfStar | `dwarfstar`, `compile`, one of `ds4-qwen`, `ds4-flash`, `ds4-next` | Build the pinned ds4 source for Metal, CUDA or a supported AMD target. The conversions enter at Large, Extra large and Ultra respectively. Follow the supplied model notes for the required SSD, memory and backend. |
| Linux, macOS or Windows applications | `desktop`, `mistral-gpu` | Extra large adds Jan, Lemonade, exo and selected Linux NVIDIA mistral.rs binaries. Some applications fetch an engine on first use. |
| Android | `phone`, `reader-apps`, `first`, `paperback` | Review PocketPal AI, ChatterUI and Kiwix APKs, verify the signer and test local import. The filtered trial alone contains data for this target. |
| Speech and vision | `whisper`, `speech-tools`, `portable`, `vision-tools`, `sound-original`, `visual-original` | Check the correct whisper.cpp, ONNX Runtime or stable-diffusion.cpp build. Original pipelines may need separate processors, codecs and Python packages. |
| Readers, retrieval and adaptations | `readers`, `reader-apps`, `sql`, `retrieval`, `serve-python` | Use Kiwix for ZIM files, DuckDB for Parquet, an embedding model plus a separate reranker for retrieval, and PEFT for adapter work. Index creation and model integration are separate tasks. |
| Recovery | `boot`, `ubuntu`, `copies`, `host-tools`, `source`, `engine-source` | Debian and Ubuntu media, a WSL image, rclone, restic, selected Ubuntu packages, source snapshots and build notes. Create boot media on a different device. Back up your system image, working software and credentials securely. |

The Linux driver archive targets NVIDIA 595.58.03 on x64 and SBSA. The selected CUDA 13.0.3 compiler, runtime and math components cover Linux x64, Linux SBSA and Windows x64. They are separate component archives. A compatible kernel, headers, firmware and vendor-qualified driver are still required. Check [NVIDIA’s redistribution manifests](https://developer.download.nvidia.com/compute/cuda/redist/) and your machine vendor's guidance. Prepare Apple developer tools, Microsoft runtimes, Windows drivers, ROCm and host-specific packages separately where necessary.

## Checkpoint evidence

The `serving` array links each source to a serving suggestion. `source` is a zero-based source index. `systems` names the OSes covered by that particular recipe. `engine`, `hardware` and `note` identify the suggested runtime, memory and caveats. `needs` lists companion collection IDs. They must exist at the same or an earlier tier. An entry can describe one usable path even when alternatives exist.

| Status | Evidence and limitations |
| --- | --- |
| `trial` | The precise CPU trial on Linux x64. Results do not extend to other operating systems or hardware. |
| `tested` | An offline Linux x64 CPU check with the pinned wheels and weights, for OLMicro or PP-DocLayoutV3. |
| `reviewed` | A source-backed setup. The publisher pairing, files and command have been reviewed. Confirm it on the exact machine you plan to use. |
| `external` | Amazon Ergo needs an additional container. Preserve the pinned image and matching driver before disconnecting. |

The [setup directory](https://so.verne.sh/setups/) covers all 76 model entries. The `profiles` list pairs OS, device, memory and card count. Individual card requirements are checked together. An optional `host` budget refers to system RAM. Apple silicon and DGX Spark use unified memory. `bySystem` identifies any platform-dependent companion collections. `setup`, `command` and `references` are also available from `soverne setup` and in the local guide.

The picker cannot inspect your GPU, drivers or available memory. Context length, quantization, offloading, batch size and caches can change the estimate. A [hardware report](https://github.com/v-e-r-n-e/soverne/issues/new?template=hardware.yml) should identify the machine, runtime version, checkpoint, context, extra packages and how networking was disabled.

## Python environments

The [Python wheels](../collections/serve-python.json) target standalone CPython 3.12.16. There are seventeen separately resolved environments. A wheel shared by several environments occupies one file on disk. The four optional [FlashInfer lists](../collections/gpu-kernels.json) extend their matching Linux server environment.

| List prefix | Target suffixes | Key packages |
| --- | --- | --- |
| `cpu` | linux-x64, linux-arm64 | CPU PyTorch 2.14.0 and Transformers 5.27.1 |
| `olmicro` | linux-x64 | CPU PyTorch 2.11.0 and Transformers 5.15.1, 42 wheels |
| `paddle` | linux-x64 | PaddlePaddle 3.3.1, PaddleOCR and PaddleX 3.8.0, 71 wheels |
| `vllm` | linux-x64, linux-arm64 | vLLM 0.35.0, 200 wheels per target |
| `sglang` | linux-x64, linux-arm64 | SGLang 1.0.0, 206 wheels per target |
| `mlx` | macos-arm64 | MLX-LM 0.32.2 and MLX-VLM 0.8.5 |
| `studio` | linux-x64, linux-arm64, macos-arm64, windows-x64 | Transformers, Diffusers, PEFT, sentence-transformers and supporting packages |
| `speech` | linux-x64, linux-arm64, macos-arm64, windows-x64 | qwen-tts 0.1.1 with Transformers 4.57.3 |
| `vllmcache`, `sglangcache` | linux-x64, linux-arm64 | FlashInfer 0.7.6.post1 and 0.7.4 respectively, with cubins and CUDA 13.0 JIT cache packages |

During fetch, import, backup and restore the program writes `Library/environments-1.2.0/<prefix>-<suffix>.txt` for selected systems. Each line names a local wheel path, its SHA-256 and the distribution pin. Run the installer from inside Library so those paths resolve. An explicit path distinguishes accelerator and CPU variants. Use a new environment per lock. Only combine a cache list with the exact base list it extends.

The [FlashInfer releases](https://github.com/flashinfer-ai/flashinfer/releases) publish separate JIT packages for particular GPU targets. The cache lists include the packages referenced by the matching CUDA 13.0 metapackage for each CPU architecture plus the matching cubin archive. Unsupported GPU architectures and request shapes may require first-use compilation. Rehearse an offline start with a fresh user profile.

## File tags and plans

The manifests describe publishers, files and human-reviewed hints. [assets.py](../tools/assets.py) derives the searchable tags and nonoverlapping OS subtotals.

- Every file has `section:…`, `kind:…`, `format:…`, `arch:…` and `os:…`. Add engine, hardware or language hints where relevant. The group and file share the union of their descriptive tags.
- Use `systems` for the preservation target, with values from `linux`, `macos`, `windows` and `android`. An omitted OS hint keeps shared data in every plan. A file hint overrides the group default. Use `arches` for `x64`, `arm64`, `universal`, `any` or `other`.
- A file can target more than one system. The browser uses disjoint variants and the downloader uses the per-file tags. The CSV retains the full asset tags and lists only the selected environments.
- A plan contains format 1, the catalog SHA-256, collection IDs and optionally a nonempty `systems` list. No disk path, remote URL or executable instruction belongs in a plan.
- A software wheel needs `name` in normalized `distribution==version` form and one or more known `locks`. Keep its actual filename under the collection’s `wheels/` directory. A lock cannot select two wheels for the same distribution.

## Reviewing a refresh

Use a separate working directory. Changing a publisher release requires a new edition, even when the filename is identical. Start with the [contribution guide](../CONTRIBUTING.md). The existing reviewed JSON is sufficient to build the release offline once the development dependencies are cached.

1. For Python, use [uv pip compile](https://docs.astral.sh/uv/pip/compile/) in binary-only mode. Review the direct requirements in [requirements](../requirements/) and resolve each target independently. Use the CPU PyTorch index for the CPU and OLMicro environments. Record the selected filename, package pin, public URL, SHA-256 and length. Prefer an exact CPython 3.12 wheel, then a compatible stable ABI or universal wheel.
2. Inspect the generated lock metadata and publisher terms. Compare platform and Python tags, verify hashes and deduplicate only identical wheel files. Confirm that optional FlashInfer packages match the exact base versions. A new platform requires its own lock review.
3. For Ubuntu the catalog uses the [16 December 2026 snapshot](https://snapshot.ubuntu.com/ubuntu/20261216T120000Z/). Check the signed InRelease files and their Packages.xz SHA-256 entries for noble, noble-updates and noble-security in main and universe. Follow Depends and Pre-Depends for amd64 and arm64. Confirm kernel and package compatibility on the actual target. The selected set covers build tools, DKMS, generic headers, audio, video, Vulkan, BLAS, compression and recovery utilities.
4. For model repositories, pin the immutable revision and keep the license, tokenizer, processors and indexes. Compare the index references with the selected paths. Inspect the actual runtime registry and recipe before naming a serving candidate.
5. Run `python3 -B tools/catalog.py --review` and the [development checks](../DEVELOPMENT.md). Verify public documentation and test the exact offline setup before claiming a working configuration. Keep sensitive files and actual package downloads out of pull requests.
