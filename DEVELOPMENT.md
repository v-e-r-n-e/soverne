# Developing Soverne

The Go program and static picker share one pinned catalog. All files required to build the December 2026 edition are in this checkout apart from the development tools and package dependencies. The library payload is never required for development.

## Quick checks

Use Go 1.27.5 for the published program digests and Python 3.12 for this edition. Python tooling uses the standard library. These checks run on a normal computer.

```sh
python3 -B tools/catalog.py --check
python3 -B tools/catalog.py --review
python3 -B tools/check.py
```

The first command validates the released manifests and compares them with the data embedded by Go. The second shows the effect of files in [proposals](proposals/). Both are offline. The third runs Python tests, downloads any missing Go modules, verifies them and runs Go vet and tests. Add `--race` on a host with cgo and a C compiler.

To run the program locally, build into a writable directory. The `plan` command prints the actual destination and the expected transfer size without writing library files.

```sh
work="$(mktemp -d)"
go build -o "$work/soverne" .
"$work/soverne" plan --profile trial
```

Place options before paper search terms or IDs, for example `./soverne text --dir "/path/to/archive" 0707.3139`. A normal development build includes debug information. Use the release process below to compare binary digests.

## Build and preview the website

The following commands use a POSIX shell. Start in the repository root and choose a fresh output directory outside it. The first build compiles the full downloader for six platforms and packages the vendored builder source. Later template and CSS changes need only a web rebuild.

```sh
work="$(mktemp -d)"
python3 -B tools/check.py --build "$work"
python3 -m http.server 8080 --bind 127.0.0.1 --directory "$work/release/public"
```

Open [the local preview](http://127.0.0.1:8080/). Stop the server with Ctrl+C. To update an existing build after an edit, keep the same `work` variable.

```sh
python3 -B tools/check.py --build "$work" --web-only
```

The local website builds real ZIPs from local release artifacts. It does not start a library transfer. Only serve the generated `release/public/` directory. The example deployment descriptor targets the production hostname. Forks should use their own host, site URLs and deployment configuration. No cloud account or credentials are needed to develop and test this project.

## Browser and recovery tests

Install Node.js, npm, Chrome and the `unzip` and `sha256sum` command-line tools. Override `CHROME_BIN` if Chrome is elsewhere. The tests start a loopback server for the staged site, launch a headless browser, download custom ZIPs, check the nested hashes and disconnect the browser for the recovery test.

```sh
npm ci --ignore-scripts --no-audit --no-fund
export CHROME_BIN=/usr/bin/google-chrome
python3 -B tools/check.py --build "$work" --web-only --browser
```

The automated checks exercise the presets, category filters, search, empty selections, mobile and desktop layouts, shared plans, isolated executable and plan packaging, publisher URLs, Metalink, JSON, CSV, checksum exports and the extracted recovery kit. They use the staged files. They never request a full model, run a downloaded binary or deploy a site.

## Website analytics

The hosted site uses Verne’s Google Analytics property. The build adds `web/analytics.js` after packaging the offline site. Only `https://so.verne.sh` and `https://sovereign.verne.sh` can activate the integration. Local previews, forks on other origins, 404 pages, offline copies and the downloader do not send analytics.

Each production hostname loads an empty frame from the other origin. Only that frame can load Google Tag Manager. The picker keeps its same-origin script and connection restrictions. The two hosts must stay separate origins, with no redirects between the frame URLs. The frame validates the sender and the page path before it loads the tag. It receives the path, an optional referring site origin and two fixed event names. Keep URL queries, fragments, file details and user input out of the messages.

The container sends one `page_view` per public page load. `soverne_review` counts each opening of the file list. `soverne_export_click` counts clicks on export buttons, including the optional downloader and recovery pack. These counts do not measure completed transfers. Global Privacy Control and Do Not Track skip the frame. Advertising storage and personalization are disabled. Verne’s regional consent defaults deny analytics storage in the EEA, UK and Switzerland.

## Reproduce release 1.2.0

Use Linux x86-64, Go 1.27.5, Python 3.12 and an empty build directory. The `--compare` flag checks all six program hashes and every entry in [the published checksums](docs/SHA256SUMS.txt). Run this against unmodified release sources. An intentional program change should produce different bytes.

```sh
out="$(mktemp -d)"
python3 -B tools/check.py --build "$out" --compare
```

The release script builds from a fresh staged copy using vendored modules, `CGO_ENABLED=0`, `-buildvcs=false`, `-trimpath`, stripped symbols and an empty build ID. It fixes ZIP timestamps and modes. The archive includes the [builder README](docs/BUILDER.md), the MIT license and dependency notices. The [1.0.0 source](https://github.com/v-e-r-n-e/soverne/tree/1c2471ae8b2a3beae59dc1ceb4fb25d5175fe1cc) preserves the original archive layout. The exact ZIP digest can also depend on the compression library. The digest of the extracted executable is recorded separately in [release.json](docs/release.json).

With an existing module cache, set `GOPROXY=off` to test an offline build. A copy of the [builder source release](https://so.verne.sh/releases/1.2.0/soverne-source-1.2.0.zip) includes vendored dependencies and the embedded catalog for rebuilding the CLI offline without a module cache.

## How a collection becomes a plan

1. Each JSON file in `collections/` describes a group. The group ID is the filename stem. `tools/catalog.py` validates the schema, destinations, HTTPS sources, file sizes, SHA-256 values and preset budgets. It assigns a deterministic order and derives every total. The `--review` path also reads proposed manifests without changing the released edition.
2. A release uses the compact UTF-8 JSON catalog and a small search index. Run `python3 -B tools/catalog.py "$out/pins"` to inspect both. The Go program embeds the checked-in `catalog.json.gz` so different compression libraries do not change its bytes. The plan identifies the SHA-256 of the uncompressed catalog.
3. `tools/release.py` produces the platform executables, standard plans, catalog, checksums and static pages. `web/app.js` reads the compact index. The browser verifies the selected executable before packaging it with a plan using `web/pack.js`. The separate text and Metalink exports only require the checked catalog.
4. `tools/recovery.py` prepares an offline picker with local fonts and the complete file list. The browser adds all six standalone executables and source on request. The resulting kit still needs a separate copy of the selected library files.

### Preparing a new edition

Use a new checkout. Review a proposal against its primary source and current terms. Copy accepted manifests into `collections/`, remove the corresponding proposals, update the edition, program version, expected plan sizes, documentation and tests, then run `python3 -B tools/catalog.py --update`. That command replaces the embedded catalog in the checkout. It is unnecessary for ordinary proposals. Rebuild every target and verify the new release before distributing it. Preserve older versioned URLs and their exact bytes so earlier plans remain usable.

### Refreshing publisher records

The reviewed manifests are sufficient for a normal build. For large metadata refreshes, [publishers.py](tools/publishers.py) records the original 1.0.0 importer. The checked-in manifests are authoritative, including subsequent additions and tier changes. See the [current software inventory and refresh notes](docs/SOFTWARE.md). The original importer accepts metadata in a separate working directory and writes to a **new** directory for comparison. A later snapshot may have different files and licenses. Never silently substitute a new edition for a missing URL.

| Relative input | Contents |
| --- | --- |
| `meta/hf/` | Public Hugging Face repository metadata with file sizes, commit, sibling blob IDs and LFS digests. Prefix dataset filenames with `datasets--`. Use the repository API with blob metadata enabled |
| `sha/` | One text file per verified small Git blob ID containing the independent SHA-256 |
| `meta/soft/` | Publisher JSON for GitHub release assets and `kiwix-bins.json` for reader downloads |
| `more/` | Per-file JSON for source snapshots and Debian media, with name, URL, size and SHA-256 |
| `meta/kiwix/` | The Kiwix catalog as `zims.xml` and individual Metalink records under `pins/` |

From the metadata directory, run `python3 -B /path/to/tools/publishers.py proposed-collections`. If there are unresolved Git blobs, review the list and run `tools/verify_small.py` with its path, then rerun the importer. The optional `tools/kiwix.py --pin` and `tools/check_indexes.py /path/to/catalog.json` commands make network requests. Only use reviewed inputs with those tools. The former obtains Metalink sizes and digests. The latter checks tensor indexes and the arXiv snapshot manifest. Neither establishes the integrity of a full library. Use `soverne verify` on the actual destination for that.

## Reviewing alternate sources

`tools/check_modelscope.py /path/to/catalog.json` checks public inventory metadata against the pinned HTTPS mirrors. It uses anonymous network requests. The tool checks revisions, paths, sizes and published hashes. Perform actual transfer checks separately for representative files, including range support.

`tools/check_torrents.py snapshot.jsonl /path/to/torrents` reads a saved OpenFace snapshot and local metainfo named by v2 info hash. It checks the info dictionaries and both hash versions, including piece layers. It does not join a swarm. Treat other provider listings as separate evidence. Compare selected file paths and lengths, record the revision and keep the independent file SHA-256 for local import.

The browser tests compare plain URLs and RFC 5854 metadata to the compiled catalog, confirm that executable downloads require a separate action, check the contents of custom ZIPs and exercise an offline recovery pack. A digest comparison checks reproducibility. It cannot establish the trustworthiness of downloaded software.

## Artwork

The original WebPs under `art/` are ready for the picker. To render them again, use Blender 5.0.1 with DejaVu Sans Mono in the location used by `tools/drive.py`. Run the following from the project root after building the site and installing browser test dependencies. Change the output directory if you want to keep a previous render.

```sh
project="$PWD"
mkdir -p "$work/art"
for size in 1 8 24; do
  (cd "$work/art" && blender --factory-startup -b -t 8 --python-exit-code 1 -P "$project/tools/drive.py" -- "$size" 1)
done
(cd "$work" && node "$project/tools/cover.cjs")
```

The preview image uses the currently staged page. Review the artwork before replacing the source assets and rebuilding the site.
