# Proposed collections

Add a UTF-8 JSON manifest here to try a change without rewriting the released catalog. Start from [the Python pocket manual](../collections/paperback.json) for a one-file example.

- To propose a correction, copy the matching manifest from `collections/` here with the same name and change the relevant fields.
- To propose a new group, use a new lowercase ID. Match its filename and the first directory in every file path to that ID.
- To try a change affecting several groups, include all the proposed manifests together.

Run `python3 -B tools/catalog.py --review` from the repository root. It overlays the draft files in memory, checks paths, digests, hostnames and capacities, then reports the change in bytes for each preset. The command opens no source links and writes no files.

The live builder ignores this directory. The maintainer reviews the source, terms and offline usefulness before promoting a proposal in a future edition. For suggestions without a manifest, [open a collection issue](https://github.com/v-e-r-n-e/sovereign/issues/new?template=collection.yml).
