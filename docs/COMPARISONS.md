# Related projects

Start with what needs to work after the network goes away. For a family or classroom that needs a shared library today, look at Project NOMAD or Internet-in-a-Box. To keep exact model revisions, runtime packages and references across several machines, use the [Soverne picker](https://so.verne.sh/). For a single model, a local model manager may be enough.

Soverne prepares a drive. It checks downloaded bytes, records where they came from and can restore a second copy offline. It leaves model execution, indexing, training and server administration to other tools. The [software inventory](SOFTWARE.md) lists which components are actually in the catalog. This comparison describes the linked projects’ published purposes. Inclusion here does not imply a benchmark, security review or offline test.

## Closest alternatives

| Project | What to try it for |
| --- | --- |
| [Project NOMAD](https://github.com/Crosstalk-Solutions/project-nomad) | Run a local server for a household or school with reference material, courses, maps and optional AI. |
| [Internet-in-a-Box](https://github.com/iiab/iiab) | Share a library over local Wi-Fi from small hardware such as a Raspberry Pi. |
| [Apocalypse Drive](https://github.com/hratterman/apocalypse-drive) | Carry a USB knowledge library and ask questions using material from its offline sources. |
| [Offline Emergency Library](https://github.com/elhajahmadj/offline-emergency-library) | Download a preparedness library with local models, document search, maps and manuals. |
| [Survival Pack](https://github.com/AgriciDaniel/Survival-pack) | Explore a scripted setup for local models, Wikipedia, reference books and voice. |
| [Offline Wiki AI](https://github.com/ThePatientLearner/offline-wiki-ai) | Combine Kiwix ZIM files with an Ollama model for Wikipedia questions. |
| [Just In Case](https://github.com/companionintelligence/JustInCase) | Search an offline collection selected for emergencies. |
| [Local Offline Knowledge Index](https://github.com/smcolby/loki) | Explore local indexing of collected knowledge. |
| [Svalbard](https://github.com/pkronstrom/svalbard) | Compare curation and long-term knowledge preservation priorities. |
| [Lastbook](https://github.com/Immortal-Protocols/lastbook) | Combine reference material, maps, video and offline AI for practical tasks. |

Review install scripts, upstream terms and host requirements before using any of these. A project may need internet access to provision the first machine.

## Readers and retrieval

| Project | Useful when |
| --- | --- |
| [Kiwix](https://kiwix.org/en/) and [kiwix-tools](https://github.com/kiwix/kiwix-tools) | You want to read, search or locally serve ZIM archives. Try an actual lookup offline before depending on an edition’s search index. |
| [Kolibri](https://learningequality.org/kolibri/) | You need an offline learning platform with courses, learners and lessons. |
| [ArchiveBox](https://github.com/ArchiveBox/ArchiveBox) | You want to capture selected websites and bookmarks while they are still online. |
| [DuckDB](https://github.com/duckdb/duckdb) | You need SQL over local Parquet or JSON data without importing the entire archive into a server. |
| [Zotero](https://www.zotero.org/) | You want a curated personal research library, citations and notes. |
| [Open WebUI](https://github.com/open-webui/open-webui) and [AnythingLLM](https://github.com/Mintplex-Labs/anything-llm) | You want a conversation interface and document retrieval. Prepare embeddings, indexes and any supporting services separately. |

## Local serving

| Machine or use | Projects to compare | Decision to make |
| --- | --- | --- |
| CPU or mixed desktop fleet | [llama.cpp](https://github.com/ggml-org/llama.cpp), [llamafile](https://github.com/mozilla-ai/llamafile), [KoboldCpp](https://github.com/LostRuins/koboldcpp), [mistral.rs](https://github.com/EricLBuehler/mistral.rs) | Confirm the exact model architecture, quantization, context budget, CPU instructions and backend. |
| A local chat application | [Ollama](https://github.com/ollama/ollama), [Jan](https://github.com/janhq/jan), [LM Studio](https://lmstudio.ai/docs/app/offline), [Lemonade](https://github.com/lemonade-sdk/lemonade) | Check local imports and whether the app needs to download a backend or duplicate a model into its own store. |
| Apple silicon | [MLX-LM](https://github.com/ml-explore/mlx-lm), [MLX-VLM](https://github.com/Neywa-Labs/mlx-vlm), [oMLX](https://github.com/jundot/omlx), [vLLM Metal](https://github.com/vllm-project/vllm-metal) | Verify unified memory, macOS version, Metal support, and whether the checkpoint uses MLX or GGUF. |
| Continuous GPU serving | [vLLM](https://github.com/vllm-project/vllm), [SGLang](https://github.com/sgl-project/sglang), [TensorRT-LLM](https://github.com/NVIDIA/TensorRT-LLM) | Check model support, GPU type and count, kernel availability, driver ABI, context and concurrency. |
| NVIDIA prepared cores | [Hyperflare Inference](https://github.com/NVIDIA/hyperflare-inference) and [recipes](https://github.com/local-inference-lab/hyperflare-recipes) | Match a signed core to the exact GPU architecture and topology. Check the publisher fingerprint independently. |
| High-memory and hybrid inference | [DwarfStar](https://github.com/antirez/ds4), [ik_llama.cpp](https://github.com/ikawrakow/ik_llama.cpp), [KTransformers](https://github.com/kvcache-ai/ktransformers) | Check supported conversions, CPU/GPU placement and storage bandwidth. Specialized formats are rarely interchangeable. |
| Intel and other devices | [OpenVINO GenAI](https://github.com/openvinotoolkit/openvino.genai), [MLC LLM](https://github.com/mlc-ai/mlc-llm), [LiteRT-LM](https://github.com/google-ai-edge/LiteRT-LM) | Check device-specific model conversion, package support and acceleration on the actual target. |
| Mobile GGUF | [PocketPal AI](https://github.com/a-ghorbani/pocketpal-ai), [ChatterUI](https://github.com/Vali-98/ChatterUI) | Confirm RAM, local storage, app signing and model import. |
| Several devices or models | [exo](https://github.com/exo-explore/exo), [llama-swap](https://github.com/mostlygeek/llama-swap), [LocalAI](https://github.com/mudler/LocalAI), [RamaLama](https://github.com/containers/ramalama) | Decide whether to split work across machines, switch local models, host APIs or preserve a container runtime and its images. |
| Audio and images | [whisper.cpp](https://github.com/ggml-org/whisper.cpp), [Qwen TTS](https://github.com/QwenLM/Qwen3-TTS), [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp), [Diffusers](https://github.com/huggingface/diffusers) | Keep the right codecs, processors, tokenizers, encoders, schedulers and model files. A text server alone may be insufficient. |

## Transfer, recovery and preservation

| Project | Useful when |
| --- | --- |
| [Hugging Face Hub](https://huggingface.co/docs/huggingface_hub/guides/download) | You want one revision, a subset or the complete tree from one Hub repository. |
| [aria2](https://aria2.github.io/) | You need a general transfer client for links, Metalinks or torrents you already have. |
| [rclone copy](https://rclone.org/commands/rclone_copy/) | You want to move files between local and remote stores. Review the destination and use a dry run first. |
| [restic](https://restic.readthedocs.io/en/stable/) | You need encrypted, versioned snapshots of personal work and environments in addition to a recoverable library. Preserve the repository password separately. |
| [git-annex](https://git-annex.branchable.com/) | You track large files and copies scattered across many disks. |
| [Syncthing](https://syncthing.net/) | You want ongoing synchronization across machines. Keep an independent recovery copy in case changes or deletions propagate. |
| [Debian jigdo](https://www.debian.org/CD/jigdo-cd/) | You want to rebuild a specific Debian image while reusing files you already have. |
| [Ninite](https://ninite.com/) and [balenaEtcher](https://etcher.balena.io/) | You need a Windows application installer or a tool to write boot media. Writing a disk image can erase the destination. Keep it separate from your library. |

## Model sources and portable lists

| Service or tool | How it fits |
| --- | --- |
| [ModelScope](https://github.com/modelscope/modelscope) | Fetch a specific revision from a second model registry. Check the exact bytes, since a repository with the same name can contain different files. |
| [OpenFace](https://github.com/openface-ai/openface) | Discover torrent snapshots and inspect repository file lists and piece metadata. |
| [Pirate Face](https://pirateface.co/how-it-works) and [Duke’s Archives](https://models.nir.rip/) | Find additional peer distribution records. Compare the revision, license and selected hashes first. |
| [IPFS](https://docs.ipfs.tech/concepts/content-addressing/) | Identify an object by its CID. You still need a provider or a pinned copy and verification of the resulting file. |
| [Metalink](https://www.rfc-editor.org/rfc/rfc5854.html) and [aria2](https://aria2.github.io/manual/en/html/aria2c.html) | Move a list of HTTPS sources, mirror priorities, expected paths and hashes into a general-purpose download manager. |
| [llmfit](https://github.com/AlexsJones/llmfit) | Compare candidate models against a particular computer’s hardware. Keep the exact runtime and test it disconnected. |

[Review the selected files](https://so.verne.sh/#builder) before transferring anything. You can inspect the URLs and hashes without executing Soverne. The [source notes](https://so.verne.sh/sources/#alternate) distinguish reviewed HTTPS routes, torrent metadata and file-level content identifiers.

## A fair offline comparison

Pick the same machine, model, documents and time budget for every candidate. Record first-download bytes, working space, peak memory, time to first answer, the source of that answer and additional packages fetched on first use. Then disconnect the network, start with a fresh profile and repeat. Finally restore one model, one reader and one document onto a second machine. Record any missing dependencies, prompts, credentials or services.

A useful contribution is a [hardware report](https://github.com/v-e-r-n-e/soverne/issues/new?template=hardware.yml) with those results. Keep personal data and private network details out of public issues.
