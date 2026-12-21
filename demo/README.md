# demo/: the Lantern drawing set (WS-C shell)

A static site of six sheets drawn like an engineering drawing set. It reads result files and replays them; no live cluster runs behind it.

- **Owner:** WS-C writes the shell; M8 fills it with real results.
- **Grady's core:** none here (he reviews the claims).
- **Make targets:** `mk/demo.mk` only (`demo-serve`, `demo-fixtures`, `demo-a11y`). CI: `.github/workflows/demo.yml`.
- **Contract:** result files follow `DESIGN.md` section 6; WS-F owns the schema.

**Status: shell on fixture data. Every value on every sheet is `[X]`. Nothing is measured.** Real results go in at M8 ([`../briefs/M8-demo-sheets.md`](../briefs/M8-demo-sheets.md)).

## Open it

- The sheets fetch JSON, so they need HTTP, not `file://`.
- From `lantern/`:

```bash
make demo-serve
```

- Then open http://127.0.0.1:8765/ (sheet A-00, the index).
- Without the root `Makefile`, the same thing:

```bash
python3 -m http.server 8765 --bind 127.0.0.1 --directory demo
```

- With JavaScript off, every sheet still reads: each drawing is static SVG showing one state, and every `[X]` is a plain link to its file.

## The sheets

| Sheet | File | View | Interaction |
|---|---|---|---|
| A-00 | `index.html` | Drawing index, symbols, general notes | none |
| A-01 | `a-01.html` | Plan of the cluster: nodes, agents, collector, adapter, scheduler | section bubble links to A-02 |
| A-02 | `a-02.html` | Section A–A through one request, app to network | pick a fault: the red cloud moves to the layer, the revision note shows the evidence, the time chain re-binds to that fault |
| A-03 | `a-03.html` | Test sheet: two faults, no kernel signal, L3 thrash | static, four tests |
| A-04 | `a-04.html` | Floor plan: two arms side by side (CPU-% HPA, PSI HPA) | step `t = 0, 30, 60 s` (buttons or arrow keys) |
| A-05 | `a-05.html` | Schedules: E1 confusion matrix and baselines, E5 overhead, E7 four arms | click any cell: file, JSON path, commit, command, n, hardware |

## Files

- `results.json`: the manifest. Names the results folder (`base`) and one file per key (`e1`, `e2`, `e3`, `e5`, `e7`, `e10`, `a02`, `a04`).
- `js/loader.js`: reads the manifest, fetches each file, hashes it (SHA-256, shown in the title block), fills every bound value.
- `js/sheet.js`: the three interactions (A-02 picker, A-04 steps, A-05 cell detail). Nothing else moves.
- `css/sheet.css`: all tokens (colours in OKLCH, five type sizes, 4px grid, two motion durations).
- `fixtures/make-fixtures.mjs`: writes `fixtures/run-FIXTURE/*.json`. Every metric is the string `[X]`; every file has `"fixture": true`.
- `check-a11y.sh`: Lighthouse accessibility on all six pages; fails below 100.

## How a number gets on the page

- Each value in the HTML carries its source:
  - `data-src="e1#metrics.confusion.loss.network"`
  - the part before `#` is a key in `results.json`;
  - the part after is a dot path into that JSON (array items by index, e.g. `dns.0.latency_us`).
- Optional `data-unit=" µs"` and `data-digits="1"` format numbers.
- The loader turns the value's link into `<file>#<path>`, so every number opens its own file.
- Anything that is not a finite number (missing, `null`, `"[X]"`) shows as `[X]`.
- The title block of each sheet (`data-tb-src`) shows the file's `commit`, `n`, `hardware`, `kernel`, `command` and its hash.

## Swapping fixtures for real results (M8)

- No code change. Two steps:
  - write the real files into `bench/results/<date>-<commit>/` (WS-F's scripts);
  - edit `results.json`: set `base` to that folder (relative to `demo/`, or copy the folder under `demo/` for a static deploy), set `"fixture": false`, set `label`.
- If WS-F's schema names a field differently, change the `data-src` paths in the HTML (markup only).
- What changes by itself when real numbers arrive:
  - A-02: the cloud moves to the layer the measured verdict names (not the expected one), and the time chain is drawn to scale when every layer time is a number;
  - the stamp turns from "Preliminary: fixture data" to "Issued: <label>";
  - every `[X]` becomes the value.
- Still to do by hand in M8: the A-04 hatching density from real PSI (fixture hatch is drawn in red and labelled), the p99 line in the A-04 strips, and running `bench/check-numbers.sh`.

## What the sheets read (shape the fixtures follow)

- Top level of every file, from `DESIGN.md` section 6: `hardware`, `kernel`, `cpu_pinning`, `n`, `command`, `commit`, `metrics`. Plus `fixture` (true only for fixtures) and `trace_file`.
- `e1`: `metrics.confusion.<fault>.<verdict>`, `metrics.recall.<fault>`, `metrics.precision.<verdict>`, `metrics.baselines.{majority, simple_rule, per_service_correlation}`.
- `e2`: `metrics.{loss_neighbour, dns_throttle}.{verdict, runner_up, confidence, runs, both_named}`.
- `e3`: `metrics.compute.{verdict, named_in_app_pct, runs}`.
- `e5`: `metrics.load_rps`, `metrics.arms.{agent_off, probes_only, sched_probes_off, full}.{p50_us, p99_us, p999_us, agent_cpu_pct, agent_rss_mib, ring_drops_per_min}`.
- `e7`: `metrics.slo_ms`, `metrics.arms.{cpu_hpa, psi_hpa, psi_placement, both}.{p99_ms, slo_violation_min, replica_min, flaps}`.
- `e10`: `metrics.{psi_cpu_some_change, victim_p99_change_pct, runs}`.
- `a02` (replay of E1 slow spans): `faults.<fault>.span.{duration_ms, layers_ms.<layer>, remainder_ms, verdict, confidence, runner_up, evidence}`; `evidence` is the evidence query response from `DESIGN.md` section 6.
- `a04` (replay of one E7 run): `slo_ms`, `arms.{cpu_hpa, psi_hpa}.steps.{0,30,60}.{replicas, p99_ms, nodes.<node>.psi_cpu_some_avg10}`.
- Faults: `loss, delay, dns, conntrack, throttle, neighbour, compute, control`. Verdicts: `in_app, cpu_sched, cpu_throttle, dns, conntrack, network, downstream, unknown`. Layers: `app, runtime, socket, tcp, qdisc, conntrack, nic, network`.
- WS-F's schema (`bench/schema/result.schema.json`) makes `commit`, `hardware`, `kernel` and `cpu_pinning` objects; the title block says them in one line (sha, CPU model and count, kernel release). A metric written as an `estimate` object (`value`, `unit`, `n`, `ci`) shows its value and unit.
- File names follow `bench/results/<date>-<commit>/<experiment>.json` (`e1.json` …). `a02-replay.json` and `a04-replay.json` are demo replays of E1 spans and one E7 run; M8 decides which bench script writes them.
- These metric names are the demo's proposal. WS-F owns the schema; where they differ, the HTML paths follow WS-F.

## Look (and why it isn't Kiln)

- Whiteprint on drafting film: off-white paper, graphite lines, one ink (deep indigo), red only for revisions (faults). Light theme.
- Orthographic only: plan (A-01, A-04), section (A-02, A-03). No isometric boxes, no navy, no orange.
- Drafting conventions doing real work:
  - revision clouds with numbered triangles mark faults; the number is the fault's row on A-02;
  - dimension lines carry times, chained so the parts add up to the span;
  - a section bubble on A-01 links to the sheet that draws the cut;
  - hatching shows pressure on the floor plan;
  - schedules are the tables; each sheet has a title block with revision (= commit), data (= file + hash), hardware, n, scale.
- Static first: states change only on a click (fault, step, cell). The cloud’s move is the only motion (`--move: 300ms`, ease-in-out); with reduced motion it jumps. Nothing animates on load.

## Checks run for this shell (2026-12-20)

- Lighthouse 12.8.2 accessibility: 100 on all six pages (`demo/check-a11y.sh`, Chrome on macOS).
- Swap test: a throwaway results folder with numeric values (outside the repo) moved the A-02 cloud to the measured verdict's layer, drew the chain to scale and turned the stamp to "Issued".
- Not yet checked: a real phone (the drawings scroll sideways under 960 px wide, so SVG text never drops below 12 px), and the GitHub workflow itself (it assumes `lantern/` is the repo root).
