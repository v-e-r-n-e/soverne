# Soverne 1.2.0

Edition 2026.12.2 covers 142 collections. Start with the [843 MB trial](https://so.verne.sh/#trial) to check your storage and connection. The [picker](https://so.verne.sh/) shows the effect of each change before you download anything.

| Preset with all targets | Collections | Files | Payload in bytes |
| --- | ---: | ---: | ---: |
| Large | 61 | 2,001 | 915,033,846,541 |
| Extra large | 131 | 7,583 | 7,654,819,613,376 |
| Ultra | 142 | 10,693 | 23,487,527,117,040 |

Allow extra space for formatting, temporary files and software you extract. A backup needs its own disk space. With two 24 TB disks you can keep a complete Ultra library on each if the usable space permits.

## Changes

- Sovereign is now [Soverne](https://so.verne.sh/). The earlier site address and versioned downloads remain available.
- Review the selected files, open publisher links or save a plain text URL list. A [Metalink export](https://so.verne.sh/guide/#manager) adds paths, byte sizes, mirrors and SHA-256 hashes for a compatible download manager.
- One optional native executable per platform covers HTTPS, resumable transfers, 64 MiB checkpoints, backups, verification, local catalog search and paper extraction. A standalone launch offers presets. A custom ZIP contains the same program and a small JSON plan.
- The [76 model setups](https://so.verne.sh/setups/) include hardware filters, dependencies, local commands and reference links. Separate Linux CPU environments for OLMicro and PP-DocLayoutV3 were exercised offline. Rehearse your own setup before relying on it.
- The catalog includes 2,144 matching ModelScope links, 95 distinct torrent identities and 45 file CIDs. Peer transfers require a separate client. See [alternate sources](https://so.verne.sh/sources/#alternate) for coverage and limits.
- Use `catalog`, `setup` and `sources` offline. Use `--no-hf` or `--prefer-mirrors` for transfers and `import --from` to check and copy existing files. The [command guide](BUILDER.md) covers recovery, backups and upgrades.
- The recovery pack includes the offline picker, catalog, model setups, source and all six executables. Back up your selected files separately.

## Keeping a 1.1.0 library

All 10,669 files retain their paths, sizes and SHA-256 values. This edition adds 24 distinct wheels totaling 484,446,325 bytes. Keep the original program and plan with the [1.1.0 checksums](https://so.verne.sh/releases/1.1.0/SHA256SUMS.txt). Old plans use a different catalog hash. Select the equivalent collections in this edition, save the new plan as `soverne-plan.json` and follow steps 2–4 below. Existing matching files stay on disk. The lock and verification log retain their original internal names for compatibility.

## Keeping a 1.0.0 library

All 8,736 original files keep their destination paths, lengths and SHA-256 digests. The selection and catalog digest have changed.

1. Keep your original program, plan and recovery pack together. Use the [original checksums](https://so.verne.sh/releases/1.0.0/SHA256SUMS.txt) and [1.0.0 instructions](https://github.com/v-e-r-n-e/soverne/blob/1c2471ae8b2a3beae59dc1ceb4fb25d5175fe1cc/docs/BUILDER.md) for that edition. Finish any interrupted transfers with the matching program.
2. Back up your library before updating. Save any customized guide separately. Download a fresh 1.2.0 plan and program into a new folder. An older plan will fail the catalog check.
3. Point `plan --dir` at the parent of the existing `Library` folder and review the selected groups, available space and backup destination. Run `fetch` with the same options. Matching data can be reused. Removing a group from the selection leaves its files on disk.
4. Run `verify` on both copies with the new plan. Keep old plans if you need to check groups that you excluded from the new one. Open the local guide and try your intended workflow while disconnected.

The builds are unsigned. Compare the [release checksums](SHA256SUMS.txt) and [executable digests](release.json) before use. [Report an issue or contribute a hardware result](../CONTRIBUTING.md) with version information and sanitized details.
