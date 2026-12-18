# Scope of the project license

The [MIT License](LICENSE) covers the original Soverne program, website, tooling, tests, documentation and original illustrations. The rights in third-party collections remain with their respective holders. No archive payload, model, research paper or operating system image is included in this repository.

## Fonts and libraries

The website includes Saira Semi Condensed and IBM Plex Mono under the SIL Open Font License 1.1. Preserve both the [Saira notice](docs/saira-OFL.txt) and the [Plex notice](docs/plex-OFL.txt) with the font files.

The Go dependencies listed in [go.mod](go.mod) have their own licenses. The builder source archive includes vendored code and its notices. The release script checks `THIRD_PARTY_NOTICES.txt` against the vendored sources. Each executable includes these notices and the project license. Use `soverne licenses` to read them.

## Catalog

Collection metadata includes publisher names, factual file records, revision identifiers, byte counts and checksums. See the `sources` array of each [collection](collections/) and the [selection notes](https://so.verne.sh/sources/) for attribution and terms.

Third-party software, weights, datasets and individual works may carry different restrictions, even within one collection. For example, the permissions attached to an index can differ from those for an indexed paper. Check the actual source and version for your use. A working download does not establish redistribution rights.

The [security guide](SECURITY.md) describes what the integrity checks cover.
