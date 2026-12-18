# Soverne

Build a drive of AI models, Wikipedia, repair manuals, books, maps and research papers that you can use offline.

[Choose a library](https://so.verne.sh/) · [Optional downloader](https://so.verne.sh/downloads/) · [Read the field guide](https://so.verne.sh/guide/) · [Contribute](CONTRIBUTING.md)

![Soverne offline AI library, available for 1 TB, 8 TB and 24 TB drives](art/cover.png)

Choose a drive size, the systems you want to support and the collections you want to keep. **Review files** opens a searchable list of publisher links, sizes and checksums. You can download files directly or save a plain text list. Use [Metalink with aria2](https://so.verne.sh/guide/#manager) for batches that preserve the folder tree.

You can use the catalog without running Soverne. The optional Go program adds resumable transfers, verification, backup, offline recovery and paper search.

| Plan | Drive | Download | What it adds |
| --- | ---: | ---: | --- |
| [Trial](https://so.verne.sh/#trial) | Any with enough space | 843 MB | A small Qwen model, llama.cpp, Kiwix, a Python manual and a paper sample |
| [Large](https://so.verne.sh/?size=large) | 1 TB | 915 GB | Local models, serving tools, books, Wikipedia, maps and the arXiv index |
| [Extra large](https://so.verne.sh/?size=extra-large) | 8 TB | 7.65 TB | Larger original weights, additional languages, training datasets and research text |
| [Ultra](https://so.verne.sh/?size=ultra) | 24 TB | 23.49 TB | Larger model checkpoints and an arXiv archive with PDFs for about 3.13 million papers |

Each larger preset contains the smaller ones. See the [1.2.0 changes and upgrade instructions](docs/RELEASE.md) if you already have a library. The figures above include software for every target. Shared files count once. Figures use decimal units, rounded for display. Leave space for formatting, extraction, indexes and updates. Storage capacity says little about which models your computer can run.

## One portable program

Choose the [executable](https://so.verne.sh/downloads/#program) for the computer doing the downloading. It includes its HTTPS client, catalog, 64 MiB checkpoints, backup and restore tools, paper search and extraction. Linux, macOS and Windows are available for x64 and ARM64. You can save library software for any combination of Linux, macOS, Windows and Android, regardless of your download computer.

To include a custom selection, use **Review files → Download in bulk → Optional Soverne downloader**. The browser checks the program digest and puts the unchanged executable and a JSON plan in one ZIP. Extract both files together. The program asks you to choose a destination and confirm the transfer. With a standalone program and no plan, select a preset on launch.

The catalog includes llama.cpp, Ollama, vLLM, SGLang, MLX, NVIDIA Flare, DwarfStar and supporting files. These target different formats and machines. Check the [serving guide](https://so.verne.sh/guide/#serving), [software inventory](docs/SOFTWARE.md) and [comparison with related projects](docs/COMPARISONS.md). Treat untested combinations as candidates and rehearse a disconnected start.

## Where the files come from

The website hosts the picker, optional downloader, recovery pack and [catalog](https://so.verne.sh/releases/1.2.0/catalog.json). Your computer fetches the library over HTTPS from Hugging Face, ModelScope, Kiwix, GitHub, Debian, Ubuntu, NVIDIA, PyPI, PyTorch, OpenAI and their mirrors. Some collections come from community archives, including [arXiv Complete](https://huggingface.co/datasets/secemp9/arxiv-complete). The first download needs network access. A publisher can change or withdraw a file.

Soverne requires no account. The downloader and offline library have no telemetry. The [live website](https://so.verne.sh/sources/#privacy) uses Google Analytics for page views, file list opens and export clicks. It respects Global Privacy Control and Do Not Track. Source hosts see requests for their files. The program does not install or run the software it downloads, partition a drive, or change RAID settings. See the [source notes](https://so.verne.sh/sources/) for provenance and test coverage.

## Try the downloader

The [executables](https://so.verne.sh/downloads/) are unsigned. [Review the source and verification steps](https://so.verne.sh/guide/#trust) before running one. In a terminal, change to a writable directory containing the builder. On Windows use `.\soverne.exe` in PowerShell.

```sh
./soverne plan --profile trial
./soverne fetch --profile trial
./soverne verify --profile trial
./soverne status --profile trial
./soverne papers "multiprojective space"
./soverne text 0707.3139
```

The first command previews the transfer. Check the path before typing `DOWNLOAD`. The files go in a `Library` directory beside the program unless you supply `--dir` with an existing directory. Open `Library/START.html` for the offline guide. See [downloader instructions](docs/BUILDER.md) for custom plans, pausing and verification.

To check the space for a Linux and macOS archive or make a second copy of the trial, replace the example folders with existing mount points.

```sh
./soverne plan --profile large --os linux,macos --dir "/media/main" --backup "/media/second"
./soverne backup --profile trial --to "/media/second"
./soverne restore --profile trial --from "/media/second" --dir "/media/restored"
./soverne verify --profile trial --dir "/media/restored"
```

A backup covers the selected files and rebuilds their catalog, guide and plan. Save your own files, environments, matching program and [recovery pack](https://so.verne.sh/downloads/#recovery) separately.

## Search the catalog offline

The following commands use embedded metadata. They do not connect to a publisher or peer.

```sh
./soverne catalog qwen
./soverne setup Qwen4
./soverne sources --only first --no-hf
./soverne sources --only first --magnets
```

[Alternate sources](https://so.verne.sh/sources/#alternate) include HTTPS mirrors, reviewed torrent identities and IPFS CIDs. Use `fetch --prefer-mirrors` or `fetch --no-hf` for the HTTPS policy you want. For an existing local copy, use `import --from DIR` with your plan. It checks files against the catalog before copying. Peer transfers require a separate client.

## Build from a checkout

Go 1.27.5 matches the published executables. Download Go dependencies once, then build and inspect the trial plan. No archive payload is needed for these steps.

```sh
go mod download
go test ./...
go build -o soverne .
./soverne plan --profile trial
```

For an offline rebuild, the [vendored builder source ZIP](https://so.verne.sh/releases/1.2.0/soverne-source-1.2.0.zip) includes the catalog and dependencies. The [development guide](DEVELOPMENT.md) covers all six targets, the site, recovery pack, browser checks and comparison with the published digests.

## Help improve the next edition

- [Share a hardware result](https://github.com/v-e-r-n-e/soverne/issues/new?template=hardware.yml) for one model, driver, runtime and offline setup. A failed attempt can reveal a missing dependency.
- [Suggest a collection](https://github.com/v-e-r-n-e/soverne/issues/new?template=collection.yml) with a public source and a concrete offline use.
- [Report a broken download](https://github.com/v-e-r-n-e/soverne/issues/new?template=broken-file.yml) with the collection ID, edition and redacted error.
- [Open a bug report](https://github.com/v-e-r-n-e/soverne/issues/new?template=bug.yml) or send a pull request. Corrections to the guide and reports from real hardware are welcome.

You can [test a collection proposal](proposals/README.md) with Python alone. Review uses only local metadata. It never downloads a model or alters the current catalog.

## License

The original Soverne code and documentation are available under the [MIT License](LICENSE). This includes the original builder code in the 1.0.0 release. The [third-party notices](NOTICE.md) explain how this applies to the fonts, Go dependencies and referenced collections. A catalog entry does not grant permission to redistribute its contents.
