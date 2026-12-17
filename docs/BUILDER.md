# Sovereign

A drive you can open when the network is down. [Sovereign](https://sovereign.verne.sh/) lets you select collections, download the matching plan and check the files offline. The builder reads a fixed catalog. It does not install anything, run downloaded code, format disks, alter RAID, upload local data or fetch credentials.

## Start small

Extract the entire ZIP into a short, writable folder on the destination drive, such as `E:\Sovereign`. Use a normal directory that you control. Place the program and `sovereign-plan.json` together. On Windows run `.\sovereign.exe` instead of `./sovereign`. Use the [field guide](https://sovereign.verne.sh/guide/) to verify the program before using it. Keep the program on your system disk if the archive volume disallows execution.

```sh
./sovereign plan --profile trial
./sovereign fetch --profile trial
./sovereign verify --profile trial
./sovereign papers "multiprojective space"
./sovereign text 0707.3139
```

The trial needs about 843 MB for its files plus room to work. All presets include it. The three full profiles are `large`, `extra-large` and `ultra` for 1, 8 and 24 decimal TB respectively. Use `./sovereign list` to inspect collection IDs and `./sovereign help` for options.

## Your own plan

```sh
./sovereign plan
./sovereign fetch
./sovereign verify
```

If you run the program without arguments, it shows your plan and asks for the exact word `DOWNLOAD`. Press Enter to cancel before any writes. You can use `--plan my-choice.json` or `--only first,runners,readers,paperback` instead. Add `--dir "/existing/folder"` after the command to store the library elsewhere. Add the same option to every command, including paper searches. The builder always uses a `Library` subfolder.

The destination must already exist. Check the path, mount, free bytes, disk quota, per-file limits and data cap before you start. All transfers use HTTPS. Publishers and their mirrors see download requests. There is no telemetry or login. Publishers can suspend or remove files and may have license, access or use restrictions. Confirm they suit your use. File-level catalog hashes check the selected bytes. They do not certify safety or rights.

## Interruptions and recovery

- Pause with Ctrl+C. Wait for the process to finish before ejecting the drive. Keep the partial files. Rerun the same command with the same plan, folder and release. Two transfers run at once by default. Use `--jobs 1` on a slow disk.
- An exact byte-range response lets the builder continue. If a server ignores the range, it may need to send the whole file again. Sovereign compares the prefix before appending. The displayed free-space check reserves 128 MiB beyond the estimated remaining bytes. Leave more for filesystem overhead, indexes and unpacking.
- The builder checks hashes before publishing new files. It remembers verified paths, hashes, sizes and modification times in `Library/.sovereign-verified.jsonl` to avoid rereading terabytes on every restart. This log assumes a trusted local folder. The `verify` command ignores it and hashes everything again. Use that after moving a disk, recovering from a crash or suspecting damage.
- Existing mismatched files stop the affected transfer. Move damaged copies aside before retrying. A partial that fails SHA-256 is kept as a separate rejected file when possible. The builder does not substitute another revision when a link expires.
- Open `Library/START.html` for offline instructions and a searchable list of planned files. A different selection can produce a second guide named `START-<id>.html`. Use the one printed by your last fetch. After the trial, reuse the same folder with the new plan to keep completed files.
- Check your tools with networking off. Keep a second independent copy, the builder and plan, the matching dependencies for your hardware, licenses, and the working instructions. Rehearse recovery from the copy.

## Offline paper lookup

Search reads titles from the local arXiv index, falling back to the sample. Add `--abstract` to include abstracts, and `--limit 5` before a query to limit results. Text and PDF export read individual rows in local Parquet files, check the recorded digest, and write to `Library/Exports`. PDFs use the newest version held in the corresponding shard. Versions and coverage vary. Treat documents and code as untrusted. Use a current reader. Check rights for the particular version of each paper.

```sh
./sovereign papers --abstract --limit 5 "solar cells"
./sovereign pdf 0705.1101
```

## Rebuild the downloadable source

The public source ZIP includes the catalog and vendored Go modules. Use Go 1.27.5 and the shell commands below on Linux or macOS. On Windows set `$env:CGO_ENABLED="0"` in PowerShell and name the executable `sovereign.exe`. The release builds disable VCS metadata. They use neither an Apple build system nor C libraries. No network connection is required for a vendored build with the matching compiler installed.

```sh
export CGO_ENABLED=0 GOWORK=off GOPROXY=off GOTOOLCHAIN=local
go test -mod=vendor -trimpath ./...
go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -buildid=" -o sovereign .
./sovereign version
```

The release ZIP and program have separate SHA-256 values. The website checks the plain release ZIP before adding a plan. Custom ZIP bytes differ from the plain release ZIP. Compare the extracted program with the per-platform program hash. Use an independently trusted source or a local rebuild if authenticity is in doubt. The catalog and every referenced collection retain their respective terms. Third-party software notices are included in the release.

