# Soverne

A drive you can open when the network is down. [Soverne](https://so.verne.sh/) lets you select collections, download the matching plan and check the files offline. The builder reads a fixed catalog. It does not install anything, run downloaded code, format disks, alter RAID, upload local data or fetch credentials.

The optional executable includes the catalog, HTTPS, transfers, checkpoints, verification, offline copies and paper search. Use `./soverne version` to identify it and `./soverne licenses` for the notices. The website also offers direct publisher links, a plain list and [Metalink](https://so.verne.sh/guide/#manager) without requiring this program.

## Start small

Save the standalone program or extract the entire custom ZIP to a short, writable folder, such as `E:\Soverne`. Use a normal directory that you control. If you have a `soverne-plan.json` file, place it beside the program. On Windows run `.\soverne.exe` instead of `./soverne`. Use the [field guide](https://so.verne.sh/guide/) to verify the program before using it. Keep the program on your system disk if the archive volume disallows execution.

```sh
./soverne plan --profile trial
./soverne fetch --profile trial
./soverne verify --profile trial
./soverne papers "multiprojective space"
./soverne text 0707.3139
```

The trial needs about 843 MB for its files plus room to work. All presets include it. The three full profiles are `large`, `extra-large` and `ultra` for 1, 8 and 24 decimal TB respectively. Use `./soverne list` to inspect collection IDs and `./soverne help` for options.

## Your own plan

```sh
./soverne plan
./soverne fetch
./soverne verify
```

With no arguments the program reads the adjacent plan or offers the four presets, prompts for an existing folder and previews the selection. To proceed it asks for the exact word `DOWNLOAD`. Press Enter to cancel before any writes. You can use `--plan my-choice.json` or `--only first,runners,readers,paperback` instead. Add `--dir "/existing/folder"` after the command to store the library elsewhere. Add the same option to every command, including paper searches. The builder always uses a `Library` subfolder.

The destination must already exist. Check the path, mount, free bytes, disk quota, per-file limits and data cap before you start. All transfers use HTTPS. Publishers and their mirrors see download requests. There is no telemetry or login. Publishers can suspend or remove files and may have license, access or use restrictions. Confirm they suit your use. File-level catalog hashes check the selected bytes. They do not certify safety or rights.

### Choose the systems to preserve

The operating system of the downloader and the software targets on your drive are independent. The default keeps every platform. An explicit list keeps shared files and matching platform-specific assets. Multiple matches are counted once. Machine architectures, drivers and available memory still matter.

```sh
./soverne plan --profile large --os linux,macos
./soverne plan --only first,runners,readers,paperback --os windows
./soverne status --profile large --os linux,macos
```

The allowed targets are `linux`, `macos`, `windows` and `android`. A saved plan specifies its targets. Use `--os` only with `--only` or `--profile`. A model can be useful for preservation even when its runtime needs a different system. The plan reports missing companions. Read the serving notes and set up the matching environment before disconnecting.

## Local catalog and other sources

Search the whole embedded catalog using `catalog` or `setup`. Multiple search words narrow the results. The sources command uses the current plan unless you provide a profile or specific IDs.

```sh
./soverne catalog code
./soverne setup qwen4
./soverne sources --only first
./soverne sources --only first --magnets
./soverne sources --only qwen-original --no-hf
./soverne plan --profile trial --no-hf
./soverne fetch --profile trial --prefer-mirrors
```

The normal order is the catalog URL followed by known HTTPS mirrors. `--prefer-mirrors` changes the order. `--no-hf` skips known Hub domains, including redirects. Use `sources --no-hf` to list files with no listed route outside those domains. Some collections have partial coverage. A listed URL may later go offline.

A magnet link or CID is a reference. Soverne does not operate a peer client. Check the rights and privacy implications before using one. To import a permitted local download, use a separate input directory. Regular files are matched against the selected catalog by name, length and SHA-256, with a content-based fallback for recognized cache names. The program asks for `IMPORT` before copying matches. It verifies the destination and leaves the input directory unchanged.

```sh
./soverne import --only first --from "/media/inbox" --dir "/media/main"
./soverne verify --only first --dir "/media/main"
```

## Interruptions and recovery

- Pause with Ctrl+C. Wait for the process to finish before ejecting the drive. Keep the partial files and their companion records. For files at least 64 MiB, Soverne flushes the data and then appends a checksummed offset and SHA-256 prefix to a `.part.sov` ledger every 64 MiB and on a clean pause. It rereads the saved prefix at restart, retaining the last valid checkpoint. Rerun the same command with the same plan, folder and release. Two transfers run at once by default. Use `--jobs 1` on a slow disk.
- An exact byte-range response lets the builder continue. If a server ignores the range, it may need to send the whole file again. Soverne compares the prefix before appending. The free-space check rounds each file to the reported allocation unit and reserves 128 MiB beyond the estimated remaining space. Leave more for filesystem overhead, indexes and unpacking.
- The downloader compares the transfer hash and a read-back hash with the catalog before publishing new files. It remembers verified paths, hashes, sizes and modification times in `Library/.sovereign-verified.jsonl` to avoid rereading terabytes on every restart. This log assumes a trusted local folder. The `verify` command ignores it and hashes everything again. Use that after moving a disk, recovering from a crash or suspecting damage.
- Existing mismatched files stop the affected transfer. Move damaged copies aside before retrying. A partial that fails SHA-256 is kept as a separate rejected file when possible. The builder does not substitute another revision when a link expires.
- Open `Library/START.html` for offline instructions and a searchable list of planned files. A different selection can produce a second guide named `START-<id>.html`. Use the one printed by your last fetch. After the trial, reuse the same folder with the new plan to keep completed files.
- Check your tools with networking off. Keep a second independent copy, the builder and plan, the matching dependencies for your hardware, licenses, and the working instructions. Rehearse recovery from the copy.

## Back up and restore without a network

Each path below is an existing folder containing, or about to contain, a `Library` directory. Keep the drives separate. Check both mount points, the selected plan and the free space. Paths that overlap are rejected. Two folders on the same volume can be lost together.

```sh
# Check both disks, then copy files as they finish
./soverne plan --dir "/media/main" --backup "/media/second"
./soverne fetch --dir "/media/main" --backup "/media/second"

# Alternatively, back up later or finish a partial backup
./soverne backup --dir "/media/main" --to "/media/second"
./soverne verify --dir "/media/second"

# Rehearse a restore into a separate folder
./soverne restore --from "/media/second" --dir "/media/restored"
./soverne verify --dir "/media/restored"
```

Both offline commands copy selected catalog files and create their guide, CSV, plain SHA-256 list, plan and applicable environment lists. They check the destination by content, preserve unrelated files and refuse to replace conflicting finished files. Move a damaged file aside before retrying. They never contact a publisher. Each drive keeps its own partial files and checkpoints. A failed backup is reported separately. Rerun `backup` after reconnecting the drive.

Use the same plan options on every command. If necessary, point `--plan` at a saved `Library/plan-<id>.json` on the backup and use the recovery program from the same edition. `status` counts sizes and partial bytes. `verify` reads the contents. Neither command changes the library.

Personal files, exports, model caches and installed environments need their own backup. Keep a separate recovery pack with a working program, software licenses and host-specific installation instructions. A complete disk image can help restore a configured machine.

## Offline paper lookup

Search reads titles from the local arXiv index, falling back to the sample. Add `--abstract` to include abstracts, and `--limit 5` before a query to limit results. Text and PDF export read individual rows in local Parquet files, check the recorded digest, and write to `Library/Exports`. PDFs use the newest version held in the corresponding shard. Versions and coverage vary. Treat documents and code as untrusted. Use a current reader. Check rights for the particular version of each paper.

```sh
./soverne papers --abstract --limit 5 "solar cells"
./soverne pdf 0705.1101
```

## Rebuild the downloadable source

The public source ZIP includes the catalog and vendored Go modules. Use Go 1.27.5 and the shell commands below on Linux or macOS. On Windows set `$env:CGO_ENABLED="0"` in PowerShell and name the executable `soverne.exe`. The release builds disable VCS metadata. They use neither an Apple build system nor C libraries. No network connection is required for a vendored build with the matching compiler installed.

```sh
export CGO_ENABLED=0 GOWORK=off GOPROXY=off GOTOOLCHAIN=local
go test -mod=vendor -trimpath ./...
go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -buildid=" -o soverne .
./soverne version
```

The website verifies the executable before packaging it with a plan. Each custom ZIP has its own bytes. Compare the extracted program with the per-platform program hash. Use an independently trusted source or a local rebuild if authenticity is in doubt. The catalog and every referenced collection retain their respective terms. Third-party software notices are included in the release.
