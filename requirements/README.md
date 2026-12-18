# Preparing a software update

These inputs describe the direct packages used in the [reviewed collection](../collections/serve-python.json). The published catalog includes precise wheel URLs and hashes for each environment. A fresh resolution may select newer transitive dependencies. Use it to propose a new edition.

For example, run this from the repository root with uv 0.13.17 in an environment using the public package indexes. The output is a candidate for review.

```sh
out="$(mktemp -d)"
uv --no-config pip compile --only-binary :all: \
  --python-platform x86_64-manylinux_2_39 --python-version 3.12.16 \
  --format pylock.toml --no-header -o "$out/pylock.vllm.toml" requirements/vllm.in
```

Resolve each combination separately. Append `--torch-backend cpu` for `cpu.in` and `olmicro.in`. For Apple silicon set `MACOSX_DEPLOYMENT_TARGET=15.0` and check the minimum macOS version of each selected wheel.

| Target | Inputs |
| --- | --- |
| `x86_64-manylinux_2_39` | cpu, olmicro, paddle, studio, speech, vllm, sglang |
| `aarch64-manylinux_2_39` | cpu, studio, speech, vllm, sglang |
| `aarch64-apple-darwin` | studio, speech, mlx |
| `x86_64-pc-windows-msvc` | studio, speech |

Each lock can list many wheels for one requirement. Select a single compatible artifact per distribution and verify its ABI, operating system, architecture, minimum platform, size and hash. Review the CUDA variant, driver, compiler and matching [kernel add-ons](../collections/gpu-kernels.json) separately. Recheck any third-party package index and license. Keep credentials, absolute paths and private mirrors out of submissions.

See the [software review procedure](../docs/SOFTWARE.md#reviewing-a-refresh) and [contribution guide](../CONTRIBUTING.md) before proposing a change. A successful resolution does not establish that inference works on a particular computer.
