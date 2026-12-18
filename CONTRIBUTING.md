# Contributing to Soverne

You can contribute without owning a large drive. A clear report about one file, a tested offline command or a correction to the field guide is useful.

## Without writing code

- [Share a hardware result](https://github.com/v-e-r-n-e/soverne/issues/new?template=hardware.yml) for one model, driver, runtime and offline setup. A failed attempt can reveal a missing dependency.
- [Suggest a collection](https://github.com/v-e-r-n-e/soverne/issues/new?template=collection.yml). Link the public source, explain one offline use and tell us what a reader needs to open it. A size estimate, license or version helps.
- [Report an unavailable file](https://github.com/v-e-r-n-e/soverne/issues/new?template=broken-file.yml). Include the edition and collection ID. A missing file and a checksum failure are different problems. Never replace a digest just to silence an error.
- [Report a builder or website problem](https://github.com/v-e-r-n-e/soverne/issues/new?template=bug.yml). A small reproduction on macOS, Windows or Linux is particularly helpful. You can test the plan command without downloading any models.
- For sensitive reports, follow [SECURITY.md](SECURITY.md). Keep private paths, access tokens, temporary signed URLs and unredacted logs out of every issue and pull request.

## A first contribution

Use GitHub's **Fork** button. Create a branch on your fork and change only the files relevant to the fix. When opening a pull request, set the base to `v-e-r-n-e/soverne` on `main`. Describe what changes for someone working offline, how you checked it, and any limitations. Normal review happens on the pull request.

| Task | Start here | Smallest useful check |
| --- | --- | --- |
| Improve the field guide | [web/guide/index.html](web/guide/index.html) | Read the new text in the rendered page |
| Propose a collection | [proposals/](proposals/) | `python3 -B tools/catalog.py --review` |
| Update the picker | [web/index.html](web/index.html), [app.js](web/app.js) and [style.css](web/style.css) | Check desktop, phone and a custom plan |
| Fix transfer or resume behavior | [transfer.go](transfer.go), [library.go](library.go) and [main_test.go](main_test.go) | `go test ./...` |
| Improve offline paper lookup | [papers.go](papers.go) | `go test ./... -run 'Paper|Search'` |

See [DEVELOPMENT.md](DEVELOPMENT.md) to build the site, verify the release and run the browser tests. Automated checks never require an archive drive or a publisher account.

## Propose a collection with JSON

Use Python 3.12 or newer. The following example copies a one-file entry for review. Edit the copy after the first command.

```sh
cp collections/paperback.json proposals/paperback.json
python3 -B tools/catalog.py --review
```

The review command prints the change in bytes for all affected presets. It reads local manifests only. Commit your proposal inside `proposals/`. Keep the released files in `collections/` and `catalog.json.gz` intact. A change to a released catalog would invalidate other people's plans.

Use a short lowercase ID such as `paperback`. Match it to the filename and the first directory in each relative path. Each file belongs to one proposal. The [example](collections/paperback.json) shows every required field.

| Field | Meaning |
| --- | --- |
| `id`, `title`, `note`, `use` | Stable ID, human-readable name, purpose and one practical offline instruction |
| `section` | One of `models`, `weights`, `tools`, `reference`, `learning`, `papers` |
| `tier` | Smallest preset containing it. 1 is Large, 2 is Extra large and 3 is Ultra |
| `trial` | Usually false. The trial is a small, working subset of Large |
| `keywords` | Optional additional search terms |
| `sources` | Array of name, public page URL, rights and version. Use an empty version only when the source offers no revision identifier |
| `files` | Array of relative path, HTTPS URL, byte size, lowercase SHA-256 and a zero-based `source` index. Optional `name` and `mirrors` fields add a label and equivalent HTTPS links |
| `systems`, `arches`, `tags` | Optional hints on a collection or file. The catalog derives purpose, format, OS, architecture and category for every asset. See [tagging and runtime conventions](docs/SOFTWARE.md) |
| `serving` | Required for models and original weights. Give each source a setup, an example command, references, OS and hardware profiles, dependencies and an evidence status. Use [a small model](collections/first.json) for the structure |
| `locks` | Wheel environment IDs, with an exact package pin in `name`. Changes must include all dependencies on the target system |

### Alternate sources and setups

- Suggest a mirror with the exact upstream revision, byte length and SHA-256 for each selected path. A ModelScope URL must identify a full commit. Include enough public metadata to repeat the comparison. A similar filename is insufficient.
- To propose a torrent, supply a public source, info hashes, revision, file count, byte sum and path comparison. Keep trackers, secrets and web seeds out of the manifest. A whole repository torrent can include extra files. Do not run or redistribute the payload to submit metadata.
- For an IPFS `cid` include evidence connecting the object and the final file. A raw CID must embed the file’s SHA-256. A DAG-PB root describes a structure and requires an independent file digest.
- For each model, include a minimal offline command, the exact working directory and any additional files, drivers or trust decisions needed. Distinguish source review from tests on real machines. Use `reviewed` unless an appropriate result or external dependency is documented. The executable presents these commands as text only.
- See the [hardware and software fields](docs/SOFTWARE.md#checkpoint-evidence) and [review tools](DEVELOPMENT.md#reviewing-alternate-sources). Never commit a personal path, authorization token, command history or a live signed URL.

### What makes an entry reviewable

1. Choose a stable public source. For Hugging Face, pin an exact revision and use the same commit in every matching download URL. Use publisher checksums where available. For small files, document the command you used to verify the bytes.
2. Include what the reader needs offline. For a model that might mean tokenizer files, configuration, a chat template, license and the correct projector. For a reference collection, identify its reader, edition, language and search limitations.
3. Describe the hardware, format and access constraints. Say whether you tried it offline or checked only the metadata. Explain where it overlaps another collection and what you would remove if space is tight.
4. Include public evidence of the applicable terms. Leave out private or gated assets, credentials, expiring links and any content you lack permission to contribute. A new download host needs a separate review.
5. Submit metadata only. No large assets, proprietary material, binaries, raw downloads or local logs belong in a proposal.

Maintainers review the publisher, dependencies, terms, download behavior, file paths and space budget before accepting a proposal into an edition. Review never adds a new third-party URL to an existing signed-off plan.

## Code changes

Keep the network boundary clear. Plans select collection IDs and optional target operating systems. Dry runs, verification, backup, restore, offline browsing and local paper search must work without a network. Tests for download behavior should use small deterministic fixtures. Protect partial files and existing user data.

Include a regression test for a bug when practical. Keep changes focused, use `gofmt` for Go and follow the style of the surrounding files. Keep keyboard focus and small screens in mind for site changes. Include screenshots for layout changes and note what you could not test.

Contribute only work that you have the right to submit under the [project license](LICENSE). Respect the separate [third-party terms](NOTICE.md).
