# bench/

Bench scripts, the result schema and the number checker.

- **Owner:** WS-F (scripts, `lib/`, `schema/`, this README, `mk/bench.mk`). Experiment bodies belong to the milestone that runs them (M4, M5, M6, M7).
- **The one rule:** every number in `README.md`, `DESIGN.md`, the demo and the resume comes from a JSON file in `results/`, written by a script in this folder. Anything not measured stays `[X]`.

## Quick start

- Create the Python venv once (needs `python3`; on Ubuntu also `apt install python3-venv`):

```bash
make bench-deps
```

- Print the hardware, kernel and pinning block of this machine:

```bash
make bench-hw
```

- Run the whole pipeline on a tiny real workload and check the schema (writes to `bench/.selftest/`, not `results/`):

```bash
make bench-selftest
```

- Run one experiment, or all of them:

```bash
make bench-e5
```

```bash
make bench
```

- Check that docs and demo only hold linked numbers:

```bash
make bench-check-numbers
```

## Where results go

- `results/<YYYY-MM-DD>-<short commit>/<experiment>.json`, one file per experiment run.
  - Example name: `results/2026-12-20-9773a5c/e5.json`.
  - `result.py` refuses to overwrite a file; pass `--force` only for a deliberate re-run.
  - Failed and partial runs are written too (`status: failed` or `partial`) and kept.
- Every file holds, beside the metrics:
  - `hardware`: CPU model, arch, logical CPUs, memory, SMT, governor, virtualization;
  - `kernel`: release, distro, BTF present, PSI present, cgroup version, `isolcpus`;
  - `cpu_pinning`: method (`taskset`, `cpuset` or `none`) and which CPUs each role ran on;
  - `n` (independent runs), `command` (the one command that remakes the file), `commit` (sha and a dirty flag);
  - `limits`: honest limits in plain words (may be empty, never missing);
  - `inputs`: raw files (histograms, fault logs) with their sha256.
- Schema: `schema/result.schema.json` (JSON Schema 2020-12). The demo loader (WS-C) reads this shape.

## Metric shapes

- **`latency`** (from `lib/hdr.py`): merged HdrHistogram summary.
  - Fields: `unit`, `count`, `min`, `mean`, `max`, `p50`, `p90`, `p99`, `p999`, `p9999`, `source` (files and sha256).
  - Percentiles are taken over all requests of all runs merged into one histogram, never an average of per-run percentiles.
- **`estimate`** (from `lib/ci.py`): `value`, `unit`, `n`, `ci` (`low`, `high`, `level`, `method`, `resamples`, `seed`).
  - Percentile bootstrap over per-run values (one value per independent run), because requests inside one run are not independent.
  - `ci` is `null` with a `ci_note` when n < 2.
- **Anything else:** numbers, booleans, strings, arrays, nested objects (for example a confusion matrix).
  - The string `[X]` is rejected anywhere in `metrics`: a result file never holds a placeholder.

## The library (`lib/`)

- `common.sh`: sourced by every experiment script.
  - `bench_need_linux`, `bench_need_path`, `bench_need_cmd`, `bench_need_make_target`: exit 2 with "NOT READY: needs ..." when an input is missing.
  - `bench_stub`: exit 2 saying who owns the missing body.
  - `bench_pin <cpus> <cmd>`: run a command under `taskset -c`.
  - `bench_write_result ...`: calls `result.py write`.
- `hwinfo.py`: the hardware, kernel and pinning blocks.
  - Linux: `lscpu -J`, `uname`, `/proc/meminfo`, `/proc/self/status` (allowed CPUs), the process's cgroup `cpuset.cpus.effective`, `/proc/cmdline` (`isolcpus`, `nohz_full`), `systemd-detect-virt`.
  - macOS: `sysctl` only, with BTF, PSI and pinning reported as unavailable (so the lib can be tested on the Mac; real numbers come from Linux).
  - Stdlib only, so it works before `make bench-deps`.
- `hdr.py merge --unit us FILES...`: merges HdrHistogram files.
  - Accepts the standard interval log (`.hlog`) or one base64 compressed histogram per line.
  - WS-A's load generator should write one of these two formats, in a stated unit.
- `ci.py --stat mean|median|proportion|p99 FILE`: bootstrap confidence interval; the seed is recorded.
- `result.py write ...` and `result.py validate FILES...`: adds hardware, kernel, pinning, date and commit, validates against the schema, writes the file.
- `selftest_workload.py`: the tiny workload behind `make bench-selftest` (process spawn timing; says nothing about Lantern).

## Exit codes of experiment scripts

- `0`: ran and wrote a result file.
- `1`: ran and failed.
- `2`: not ready. An input does not exist yet; the message names it and its owner.
- `make bench` runs all experiments, prints which were ok, not ready and failed, then validates every file in `results/`.

## Experiment scripts

| Target | Script | Owner of the body | Needs |
|---|---|---|---|
| `bench-e1` | `e1-attribution.sh` | M4 | WS-A harness, agent (M3), collector verdict (M4) |
| `bench-e1b` | `e1b-per-pod.sh` | M4 | same as E1 |
| `bench-e2` | `e2-two-faults.sh` | M5 | same as E1 |
| `bench-e3` | `e3-no-kernel-signal.sh` | M5 | same as E1 |
| `bench-e4` | `e4-false-alarms.sh` | M5 | same as E1 |
| `bench-e5` | `e5-overhead.sh` | M5 | WS-A load generator, agent, collector |
| `bench-e6` | `e6-portability.sh` | M5 | agent, WS-B Terraform and Helm chart |
| `bench-e7` | `e7-four-arms.sh` | M7 | WS-A harness, agent, adapter (M6), scheduler score (M7) |
| `bench-e8` | `e8-self-throttle.sh` | M6 | WS-A harness, agent, adapter (M6) |
| `bench-e9` | `e9-signal-speed.sh` | M6 | WS-A harness, agent |
| `bench-e10` | `e10-l3-thrash.sh` | M5 | WS-A harness, agent |
| `bench-e11` | `e11-time-to-root-cause.sh` | not assigned in `PLAN.md` | harness, agent, collector, and people |

- Each stub checks Linux, then its inputs, then stops with "body not written yet (owner: ...)".
- When writing a body: keep the file name, source `lib/common.sh`, finish with `bench_write_result`, and record pinning with `--pin role=cpus`.

## The number checker

- `check-numbers.sh` scans `README.md`, `DESIGN.md` and `demo/` (or the paths you pass) and lists numbers not linked to a result file. Exit 1 if any.
- **Flagged:** numbers with a unit (`ms`, `µs`, `%`, `MiB`, `req/s`, `x` ...), numbers after `≤ ≥ < > ~`, and `n = 30`-style counts. `--strict` flags every number.
- **Linked:** the same line names an existing `bench/results/....json` file. A link to a missing file is its own error.
- **Skipped:** code spans and fenced code, names with digits (E1, p99, v1.36, A-01), dates, `[X]`.
- **Known non-results** (config defaults, thresholds in a rule): add a regex with a reason to `check-numbers.allow`, or put `<!-- num-ok: reason -->` on the line.
- In `demo/` it reads `.html`, `.svg` and `.md` text only, not `<script>`, `<style>`, `.js`, `.css` or `fixtures/`.

## Limits of this pipeline

- The Linux path of `hwinfo.py` is written against `lscpu -J` and `/proc`; it was first run on macOS only (the dev VM did not exist yet). Run `make bench-hw` in the VM and fix anything it gets wrong.
- The commit sha is the git repo that holds `lantern/`. If `lantern/` is untracked in a parent repo, the sha is the parent's and `dirty` is `true`.
- The checker works line by line: a number on a line that also links a result file passes even if it is a different number. Keep one claim per line next to its link.
