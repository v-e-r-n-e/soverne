# Sovereign 1.1.0

Edition 2026.12.1 covers 142 collections. Start with the [843 MB trial](https://sovereign.verne.sh/#trial) to check your storage and connection. The [picker](https://sovereign.verne.sh/) shows the effect of each change before you download anything.

| Preset with all targets | Collections | Files | Payload in bytes |
| --- | ---: | ---: | ---: |
| Large | 61 | 1,977 | 914,549,400,216 |
| Extra large | 131 | 7,559 | 7,654,335,167,051 |
| Ultra | 142 | 10,669 | 23,487,042,670,715 |

Allow extra space for formatting, temporary files and software you extract. A backup needs its own disk space. With two 24 TB disks you can keep a complete Ultra library on each if the usable space permits.

## Changes

- The Compact downloader uses system curl. Full includes its own HTTPS client and an offline research paper reader. The two builds share plans, verification records and 64 MiB checkpoints.
- Use `fetch --backup` for a second copy during download, `backup --to` for a later copy and `restore --from` for offline recovery. See the [command guide](BUILDER.md) for complete examples and limits.
- Choose software for Linux, Windows, macOS and Android independently of the computer running the downloader. Each file has searchable tags. Model entries have hardware and [serving notes](SOFTWARE.md) with links to the relevant collections.
- All three presets gain additional runtimes, native packages, Python environments and matching examples. To keep room on the smaller drives, Khan Academy now starts in Extra large and the lecture collection starts in Ultra. Both remain individually selectable.
- The offline recovery pack includes the picker, source and both builds for six platforms. Save it separately from the drives and keep the plan with it. The pack contains no model weights or library data.

## Keeping a 1.0.0 library

All 8,736 original files keep their destination paths, lengths and SHA-256 digests. The selection and catalog digest have changed.

1. Keep your original program, plan and recovery pack together. Use the [original checksums](https://sovereign.verne.sh/releases/1.0.0/SHA256SUMS.txt) and [1.0.0 instructions](https://github.com/v-e-r-n-e/sovereign/blob/1c2471ae8b2a3beae59dc1ceb4fb25d5175fe1cc/docs/BUILDER.md) for that edition. Finish any interrupted transfers with the matching program.
2. Back up your library before updating. Save any customized guide separately. Download a fresh 1.1.0 plan and program into a new folder. An older plan will fail the catalog check.
3. Point `plan --dir` at the parent of the existing `Library` folder and review the selected groups, available space and backup destination. Run `fetch` with the same options. Matching data can be reused. Removing a group from the selection leaves its files on disk.
4. Run `verify` on both copies with the new plan. Keep old plans if you need to check groups that you excluded from the new one. Open the local guide and try your intended workflow while disconnected.

The builds are unsigned. Compare the [archive checksums](SHA256SUMS.txt) and [executable digests](release.json) before use. [Report an issue or contribute a hardware result](../CONTRIBUTING.md) with version information and sanitized details.
