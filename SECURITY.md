# Reporting a security problem

Please use [private vulnerability reporting](https://github.com/v-e-r-n-e/sovereign/security/advisories/new) for a suspected security flaw. If private reporting is unavailable, open a minimal issue asking the maintainer for a private channel. Leave reproduction details out of that issue.

Share the builder version, operating system, an affected collection ID if relevant, what you expected, what happened and the smallest safe reproduction you can provide. Redact credentials, signed requests, private filenames and personal information.

An ordinary missing link or publisher outage can go in the [broken download form](https://github.com/v-e-r-n-e/sovereign/issues/new?template=broken-file.yml). If a file fails verification, keep it separate and do not open it. A new digest needs a fresh comparison to an authoritative source.

## Trust boundaries

- Download plans select IDs from one embedded catalog. They cannot supply commands, arbitrary URLs or destination paths.
- Release binaries are unsigned. Inspect the source or rebuild with a trusted toolchain. A digest served beside a file is useful for integrity checks and depends on the same host for authenticity.
- Use a private directory you control. The resume log trusts local paths, lengths, hashes and modification times. Run `sovereign verify` for a full read.
- Each publisher controls its files, redirects and terms. A matching digest establishes the file version. Review third-party runtimes, models, archives, scripts and documents before use.
- Review the release process before running a fork. Never give an unreviewed change access to publishing credentials.
