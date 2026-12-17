# Sovereign

Build a drive of AI models, Wikipedia, repair manuals, books, maps and research papers that you can use offline.

[Choose a library](https://sovereign.verne.sh/) · [Get the builder](https://sovereign.verne.sh/downloads/) · [Read the field guide](https://sovereign.verne.sh/guide/) · [Contribute](CONTRIBUTING.md)

![Sovereign offline AI library, available for 1 TB, 8 TB and 24 TB drives](art/cover.png)

Select individual collections in the browser or start with a preset. The picker puts your plan in a ZIP with a small command-line builder. You choose the destination on your own computer and confirm the transfer. The program can resume interrupted downloads and verify every file again after you disconnect.

| Plan | Drive | Download | What it adds |
| --- | ---: | ---: | --- |
| [Trial](https://sovereign.verne.sh/#trial) | Any with enough space | 843 MB | A small Qwen model, llama.cpp, Kiwix, a Python manual and a paper sample |
| [Large](https://sovereign.verne.sh/?size=large) | 1 TB | 910 GB | More local models, books, Wikipedia, maps, tools and the arXiv index |
| [Extra large](https://sovereign.verne.sh/?size=extra-large) | 8 TB | 7.51 TB | Original weights, additional languages, training datasets and research text |
| [Ultra](https://sovereign.verne.sh/?size=ultra) | 24 TB | 22.30 TB | Larger model checkpoints and an arXiv archive with PDFs for about 3.13 million papers |

Every larger preset includes the smaller ones. Figures use decimal units, rounded for display. Leave space for formatting, extraction, indexes and updates. Storage capacity says little about which models your computer can run.

## Where the files come from

The website hosts the picker, builder, recovery pack and [catalog](https://sovereign.verne.sh/releases/1.0.0/catalog.json). Your computer fetches the library over HTTPS from Hugging Face, Kiwix, GitHub, Debian and their mirrors. Some collections come from community archives, including [arXiv Complete](https://huggingface.co/datasets/secemp9/arxiv-complete). The first download needs network access. A publisher can change or withdraw a file.

Sovereign has no telemetry or account system. Source hosts see requests for their files. The program does not install or run the software it downloads, partition a drive, or change RAID settings. See the [source notes](https://sovereign.verne.sh/sources/) for provenance and test coverage.

## Try the builder

Extract a [release ZIP](https://sovereign.verne.sh/downloads/) and check the program digest before running it. In a terminal, change to a writable directory containing the builder. On Windows use `.\sovereign.exe` in PowerShell.

```sh
./sovereign plan --profile trial
./sovereign fetch --profile trial
./sovereign verify --profile trial
./sovereign papers "multiprojective space"
./sovereign text 0707.3139
```

The first command previews the transfer. Check the path before typing `DOWNLOAD`. The files go in a `Library` directory beside the program unless you supply `--dir` with an existing directory. Open `Library/START.html` for the offline guide. See [builder instructions](docs/BUILDER.md) for custom plans, pausing and verification.

## Build from a checkout

Go 1.27.5 matches the published executables. Download Go dependencies once, then build and inspect the trial plan. No archive payload is needed for these steps.

```sh
go mod download
go test ./...
go build -o sovereign .
./sovereign plan --profile trial
```

For an offline rebuild, the [vendored builder source ZIP](https://sovereign.verne.sh/releases/1.0.0/sovereign-source-1.0.0.zip) includes the catalog and dependencies. The [development guide](DEVELOPMENT.md) covers all six targets, the site, recovery pack, browser checks and comparison with the published digests.

## Help improve the next edition

- [Suggest a collection](https://github.com/v-e-r-n-e/sovereign/issues/new?template=collection.yml) with a public source and a concrete offline use.
- [Report a broken download](https://github.com/v-e-r-n-e/sovereign/issues/new?template=broken-file.yml) with the collection ID, edition and redacted error.
- [Open a bug report](https://github.com/v-e-r-n-e/sovereign/issues/new?template=bug.yml) or send a pull request. Corrections to the guide and reports from real hardware are welcome.

You can [test a collection proposal](proposals/README.md) with Python alone. Review uses only local metadata. It never downloads a model or alters the current catalog.

## License

The original Sovereign code and documentation are available under the [MIT License](LICENSE). This includes the original builder code in the 1.0.0 release. The [third-party notices](NOTICE.md) explain how this applies to the fonts, Go dependencies and referenced collections. A catalog entry does not grant permission to redistribute its contents.
