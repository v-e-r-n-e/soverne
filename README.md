# Sovereign

Build a drive of AI models, Wikipedia, repair manuals, books, maps and research papers that you can use offline.

[Choose a library](https://sovereign.verne.sh/) · [Get the builder](https://sovereign.verne.sh/downloads/) · [Read the field guide](https://sovereign.verne.sh/guide/) · [Contribute](CONTRIBUTING.md)

![Sovereign offline AI library, available for 1 TB, 8 TB and 24 TB drives](art/cover.png)

Choose a drive size, then pick the operating systems and collections to preserve. Open a model entry to see the intended runtime and hardware. The picker puts your plan in a ZIP with a portable command-line downloader. Choose the destination on your computer and confirm the transfer. You can pause, resume, check every file and restore from a second drive without going online.

| Plan | Drive | Download | What it adds |
| --- | ---: | ---: | --- |
| [Trial](https://sovereign.verne.sh/#trial) | Any with enough space | 843 MB | A small Qwen model, llama.cpp, Kiwix, a Python manual and a paper sample |
| [Large](https://sovereign.verne.sh/?size=large) | 1 TB | 915 GB | Local models, serving tools, books, Wikipedia, maps and the arXiv index |
| [Extra large](https://sovereign.verne.sh/?size=extra-large) | 8 TB | 7.65 TB | Larger original weights, additional languages, training datasets and research text |
| [Ultra](https://sovereign.verne.sh/?size=ultra) | 24 TB | 23.49 TB | Larger model checkpoints and an arXiv archive with PDFs for about 3.13 million papers |

Each larger preset contains the smaller ones. See the [1.1.0 changes and upgrade instructions](docs/RELEASE.md) if you already have a library. The figures above include software for every target. Shared files count once. Figures use decimal units, rounded for display. Leave space for formatting, extraction, indexes and updates. Storage capacity says little about which models your computer can run.

## Which build to use

**Compact** uses the system copy of curl for network transfers. The ZIP is about 2.1–2.3 MB, including the catalog. **Full** adds an HTTPS client, arXiv search and paper extraction. Either build works with the same edition’s plans, 64 MiB checkpoints, verification log, backups and local guides.

Choose Linux, macOS, Windows or Android as library targets. The computer running Sovereign can be different. Both builds support x64 and ARM64 computers running Linux, Windows or macOS. Mobile apps in the library are separate downloads.

The catalog includes llama.cpp, Ollama, vLLM, SGLang, MLX, NVIDIA Flare, DwarfStar and supporting files. These target different formats and machines. Check the [serving guide](https://sovereign.verne.sh/guide/#serving), [software inventory](docs/SOFTWARE.md) and [comparison with related projects](docs/COMPARISONS.md). Treat untested combinations as candidates and rehearse a disconnected start.

## Where the files come from

The website hosts the picker, builder, recovery pack and [catalog](https://sovereign.verne.sh/releases/1.1.0/catalog.json). Your computer fetches the library over HTTPS from Hugging Face, Kiwix, GitHub, Debian, Ubuntu, NVIDIA, PyPI, PyTorch, OpenAI and their mirrors. Some collections come from community archives, including [arXiv Complete](https://huggingface.co/datasets/secemp9/arxiv-complete). The first download needs network access. A publisher can change or withdraw a file.

Sovereign has no telemetry or account system. Source hosts see requests for their files. The program does not install or run the software it downloads, partition a drive, or change RAID settings. See the [source notes](https://sovereign.verne.sh/sources/) for provenance and test coverage.

## Try the builder

Extract a [release ZIP](https://sovereign.verne.sh/downloads/) and check the program digest before running it. In a terminal, change to a writable directory containing the builder. On Windows use `.\sovereign.exe` in PowerShell.

```sh
./sovereign plan --profile trial
./sovereign fetch --profile trial
./sovereign verify --profile trial
./sovereign status --profile trial
# Full build only
./sovereign papers "multiprojective space"
./sovereign text 0707.3139
```

The first command previews the transfer. Check the path before typing `DOWNLOAD`. The files go in a `Library` directory beside the program unless you supply `--dir` with an existing directory. Open `Library/START.html` for the offline guide. See [builder instructions](docs/BUILDER.md) for custom plans, pausing and verification.

To check the space for a Linux and macOS archive or make a second copy of the trial, replace the example folders with existing mount points.

```sh
./sovereign plan --profile large --os linux,macos --dir "/media/main" --backup "/media/second"
./sovereign backup --profile trial --to "/media/second"
./sovereign restore --profile trial --from "/media/second" --dir "/media/restored"
./sovereign verify --profile trial --dir "/media/restored"
```

A backup covers the selected files and rebuilds their catalog, guide and plan. Save your own files, environments, matching program and [recovery pack](https://sovereign.verne.sh/downloads/#recovery) separately.

## Build from a checkout

Go 1.27.5 matches the published executables. Download Go dependencies once, then build and inspect the trial plan. No archive payload is needed for these steps.

```sh
go mod download
go test ./...
go test -tags compact ./...
go build -tags compact -o sovereign-compact .
go build -o sovereign .
./sovereign plan --profile trial
```

For an offline rebuild, the [vendored builder source ZIP](https://sovereign.verne.sh/releases/1.1.0/sovereign-source-1.1.0.zip) includes the catalog and dependencies. The [development guide](DEVELOPMENT.md) covers all six targets, the site, recovery pack, browser checks and comparison with the published digests.

## Help improve the next edition

- [Share a hardware result](https://github.com/v-e-r-n-e/sovereign/issues/new?template=hardware.yml) for one model, driver, runtime and offline setup. A failed attempt can reveal a missing dependency.
- [Suggest a collection](https://github.com/v-e-r-n-e/sovereign/issues/new?template=collection.yml) with a public source and a concrete offline use.
- [Report a broken download](https://github.com/v-e-r-n-e/sovereign/issues/new?template=broken-file.yml) with the collection ID, edition and redacted error.
- [Open a bug report](https://github.com/v-e-r-n-e/sovereign/issues/new?template=bug.yml) or send a pull request. Corrections to the guide and reports from real hardware are welcome.

You can [test a collection proposal](proposals/README.md) with Python alone. Review uses only local metadata. It never downloads a model or alters the current catalog.

## License

The original Sovereign code and documentation are available under the [MIT License](LICENSE). This includes the original builder code in the 1.0.0 release. The [third-party notices](NOTICE.md) explain how this applies to the fonts, Go dependencies and referenced collections. A catalog entry does not grant permission to redistribute its contents.
