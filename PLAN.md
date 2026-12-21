# Lantern + Pressure: plan

Written 2026-12-20 by the planning session. Design: [`DESIGN.md`](DESIGN.md). Sources: [`docs/sources.md`](docs/sources.md). Prior art: [`docs/prior-art.md`](docs/prior-art.md). Skills: [`docs/skills.md`](docs/skills.md). Session briefs: [`briefs/`](briefs/).

**Every number in this file is a target or `[X]`. Nothing is built or measured yet.**

## Status

| Item | Status | Updated |
|---|---|---|
| Planning (this session) | Done | 2026-12-20 |
| M0 dev box + repo layout | Done (`make devbox-check` passes; kernel 6.8.0-155-generic) | 2026-12-20 |
| WS-A harness (kind, test app, load, faults) | Not started | |
| WS-B Terraform + Helm | Written and linted (`make infra-lint` passes locally); no cluster made yet, apply waits for Grady | 2026-12-20 |
| WS-C demo page shell | Done (fixtures; real data in M8) | 2026-12-20 |
| WS-D Rust agent scaffold | Not started | |
| WS-E Go scaffolds (processor, adapter, scheduler) | Done (kind run of the scheduler and Docker images not yet checked) | 2026-12-20 |
| WS-F bench pipeline | Done (Linux `make bench-hw` not yet run in the VM) | 2026-12-20 |
| M2 first probe (Grady) | Not started | |
| M3 all probes + evidence store | Not started | |
| M4 collector verdict + confusion matrix v1 | Not started | |
| M5 overhead + hard cases + portability | Not started | |
| M6 Pressure: PSI-driven HPA | Not started | |
| M7 Pressure: scheduler score + CPU vs PSI runs | Not started | |
| M8 demo sheets A-01 to A-05 | Not started | |
| M9 write-up | Not started | |

Each session ends by updating this table and adding one line to the log at the bottom.

## What changed from `../PROJECT-IDEAS.md` after the source review

- **The gap is smaller.** DeepFlow (SIGCOMM 2023) already attaches kernel network metrics to traces, and OBI v1.0 emits TCP metrics per flow. Lantern's distinct claim is now:
  - an **automatic verdict per slow span**, with its evidence and a confidence;
  - **CPU evidence** (run-queue wait and CFS throttling of the span's own threads), which the network-focused tools leave out;
  - a **scored accuracy test**: a confusion matrix on injected faults, including a no-fault control and an in-app-compute case.
- **Pressure must rule out self-throttling.** High CPU PSI caused by the pod's own CPU limit means "raise the limit", not "add replicas" (Kubernetes PSI post, 2026-12-01).
- **Placement first, scaling second.** CPI² argues that scaling the victim is wasteful. The main Pressure experiment compares four arms: CPU-% HPA, PSI HPA, PSI placement, both.
- **The kubelet already exports PSI** (GA in v1.36). The agent reads PSI itself only if it is faster or joins better; we measure the kubelet path as the baseline.
- 🟥 **aya can't do full CO-RE from Rust yet** (Aya FOSDEM 2026 slides: Rust can't emit BTF relocations). Probes use only tracepoints whose records hold the fields; throttling and PSI come from cgroupfs. A probe that needs kernel struct fields is a decision for Grady in M3 (pinned bindings or one C/libbpf probe).
- **Baselines added:** E1 compares against a simple rule and per-service correlation (Coroot style), plus a two-pod case where per-service correlation is wrong. E7 adds Trimaran.
- **Don't claim CPI²-style antagonist detection.** PSI misses cache and memory-bandwidth thrashing. One experiment shows that honestly.
- **Prior art to cite:** DeepFlow, OBI, Coroot, KEP-5394 (PSI node taints, alpha v1.36), the Red Hat PSI descheduler work, Trimaran.

## Hardware

eBPF and PSI need a Linux kernel. macOS can't load eBPF programs or pin cores.

- 🟩 **Dev box (free): a Linux VM on your Mac.**
  - Your Mac is an Apple M4 Max with 64 GB and 16 cores, so a VM with 8 cores and 16 GB leaves plenty for you.
  - Use **Lima** with Apple's Virtualization framework, Ubuntu 24.04 LTS arm64. Its kernel has BTF and PSI (check both in M0; don't assume).
  - Run kind **inside** the VM. kind nodes are containers sharing the VM's kernel, so eBPF probes and per-pod PSI work there.
  - Why not Docker Desktop's own VM: you don't control its kernel config or boot flags, and its kernel may not ship BTF or PSI. M0 checks it once, for the record.
  - Why not a cloud VM for daily work: costs money every hour, and adds latency to every edit-build-load loop.
- 🟩 **Bench box (rented for the measuring weeks only): one x86_64 bare-metal server.**
  - Needed for M5, M7 and the final runs: pinned cores, no hypervisor noise, a stable kernel, x86 (GKE and EKS nodes are mostly x86).
  - Why bare metal and not a cloud VM: Pressure measures noisy neighbours. A shared cloud VM adds neighbours we can't see or control, which spoils the experiment.
  - Pick a monthly-billed dedicated server with at least 8 physical cores and 64 GB (for example the Hetzner dedicated range). **Check the current price when ordering**; the plan carries no price.
  - Print the hardware, kernel version, core pinning and n next to every number (`../AGENTS.md` rule 3).
- **Cloud clusters (hours, not weeks): GKE and EKS from WS-B's Terraform.**
  - Used only for: probes loading on each cloud's node kernel (portability), and one Pressure run on real node pools.
  - Create, run, destroy the same day. Every Terraform brief ends with `terraform destroy`.

## Repo layout (agreed now, so parallel sessions never touch the same files)

```text
lantern/
  agent/                 Rust workspace (aya). WS-D scaffolds; Grady owns the core files below
    lantern-ebpf/        kernel-side programs           TODO(grady) bodies
    lantern-common/      shared event structs           WS-D, Grady reviews
    lantern-agent/       user-side loader, store, API   WS-D; matching.rs and psi.rs are TODO(grady)
  collector/             Go OTel collector distro (OCB) WS-E; verdict/ is TODO(grady)
  adapter/               Go custom-metrics adapter      WS-E; scaling signal is TODO(grady)
  scheduler/             Go scheduler score plugin      WS-E; score.go is TODO(grady)
  harness/               test app, load generator, fault injector   WS-A
  deploy/kind/           kind configs, local manifests              WS-A
  deploy/helm/lantern/   Helm chart                                 WS-B
  infra/terraform/       gke/ and eks/ modules                      WS-B
  bench/                 bench scripts; results/ holds outputs      WS-F
  demo/                  static drawing-set site                    WS-C
  devbox/                Lima config and setup notes                M0
  mk/                    one Makefile fragment per workstream (mk/harness.mk, mk/infra.mk, ...)
  Makefile               M0 writes it once; it only includes mk/*.mk
  .github/workflows/     one workflow file per workstream
  docs/  briefs/  DESIGN.md  PLAN.md
```

- **Shared-file rule:** the root `Makefile` only does `include mk/*.mk`. Each workstream adds its own `mk/<name>.mk` and its own `.github/workflows/<name>.yml`. Nobody edits another workstream's folder.
- **Grady's core files** carry `TODO(grady)` stubs that compile and return a placeholder. Agents never fill them in.

## Milestones

Project A column of `../PROJECT-IDEAS.md` section 8, refined. Weeks are a guide next to a full-time job.

### M0: dev box and repo layout (week 1, half a day)
- **Goal:** a Linux VM where eBPF and per-pod PSI work, and the empty repo layout above.
- **Done when:**
  - `limactl shell lantern` gives Ubuntu 24.04 with `/sys/kernel/btf/vmlinux` present and `/proc/pressure/cpu` readable;
  - inside the VM, a kind cluster runs and a pod's `cpu.pressure` file is readable from the node;
  - `bpftool prog list` runs as root;
  - the layout above exists with the root `Makefile` and a README per folder.
- **Grady's core:** none.
- **Agent work:** `devbox/lantern.yaml` (Lima config), `devbox/check.sh` (prints kernel version, BTF, PSI, cgroup v2), root `Makefile`, folder READMEs.
- **Hardware:** the Mac. Needs Grady to approve installing Lima (`brew install lima`).
- **Brief:** [`briefs/M0-devbox-and-layout.md`](briefs/M0-devbox-and-layout.md).

### M1: harness and infra (week 1): workstreams WS-A, WS-B, WS-F
- **Goal:** a cluster, a traced test app, open-loop load and 7 faults that can be switched on and off by script; the same chart deploys to GKE and EKS.
- **Done when:** see each WS brief. In short: `make kind-up && make app-up && make load` produces traces in a local trace store, and `make fault FAULT=<name>` turns each fault on and off with a log line saying when.
- **Grady's core:** none.
- **Hardware:** dev VM; GKE/EKS for a few hours to test Terraform.

### M2: the agent loads one probe (week 1–2)
- **Goal:** Grady writes the first probe (`tcp:tcp_retransmit_skb` tracepoint), sends events through a ring buffer, and the agent prints them with the pod name.
- **Done when:** with the `loss` fault on, the agent logs retransmit events tagged with the right pod within `[X]` s; with it off, none. A failing integration test written by the agent turns green.
- **Grady's core:** `agent/lantern-ebpf/src/tcp.rs`, the event struct fields in `lantern-common`.
- **Agent work:** failing integration test, explanations, review. No probe code.
- **Hardware:** dev VM.
- **Brief:** [`briefs/M2-first-probe.md`](briefs/M2-first-probe.md).

### M3: all probes, matching and evidence store (week 2–3)
- **Goal:** probes for TCP (retransmits, handshake, state changes), DNS latency, conntrack drops, run-queue wait, plus CFS throttling and PSI read from cgroupfs. Events are matched to (pod, connection or thread) and kept in a bounded per-node store that answers "evidence for this pod, peer and time window".
- **Done when:** for each fault, the store's query returns the expected evidence kind in `[X]` of `[X]` runs (agent-written integration tests); store memory stays under `[X]` MiB at `[X]` events/s.
- **Grady's core:** all `lantern-ebpf` programs; `lantern-agent/src/matching.rs`.
- **Agent work:** evidence store, query API (HTTP + JSON), Prometheus endpoint, cgroup-to-pod metadata cache, tests.
- **Hardware:** dev VM.
- **Brief:** [`briefs/M3-probes-and-store.md`](briefs/M3-probes-and-store.md).

### M4: collector processor, first verdicts, confusion matrix v1 (week 3)
- **Goal:** a Go collector processor, after tail sampling, asks the right node's agent for evidence about each slow span and adds a verdict.
- **Done when:** `make bench-attribution` runs every fault plus a no-fault control `[X]` times and writes a confusion matrix to `bench/results/`. Whatever the accuracy, it is recorded.
- **Grady's core:** `collector/processor/lanternprocessor/verdict/` (the rules).
- **Agent work:** OCB manifest, processor factory and config, agent query client, span attribute names, the bench script.
- **Hardware:** dev VM.
- **Brief:** [`briefs/M4-collector-verdict.md`](briefs/M4-collector-verdict.md).

### M5: overhead, hard cases, portability (week 4)
- **Goal:** the numbers an expert checks first.
- **Done when:** `bench/results/` holds:
  - overhead: p99 and CPU at `[X]` req/s with agent off, probes only, full pipeline (open-loop, HdrHistogram);
  - two faults at once, a fault with no kernel signal (in-app compute), an L3-thrash neighbour (honest negative for PSI);
  - probes load and pass the smoke test on GKE and EKS node kernels (kernel versions recorded).
- **Grady's core:** fixes to his probes and rules that the results call for.
- **Agent work:** bench scripts, cloud runs via WS-B Terraform.
- **Hardware:** bench box (rent now) + GKE/EKS for a few hours.
- **Brief:** [`briefs/M5-overhead-and-hard-cases.md`](briefs/M5-overhead-and-hard-cases.md).

### M6: Pressure, PSI-driven HPA (week 5)
- **Goal:** the agent exports per-pod PSI and throttling; a Go custom-metrics adapter serves a Pressure signal; an HPA scales on it.
- **Done when:** in the noisy-neighbour scenario the HPA scales on the Pressure metric, and in the self-throttling scenario it does **not** scale out. Both logged in `bench/results/`.
- **Grady's core:** `agent/lantern-agent/src/psi.rs` signal logic (window, baseline, throttle rule), `adapter/pkg/signal/`.
- **Agent work:** adapter shell on `custom-metrics-apiserver`, APIService and RBAC manifests, HPA examples, scenario scripts.
- **Hardware:** dev VM, then bench box.
- **Brief:** [`briefs/M6-pressure-hpa.md`](briefs/M6-pressure-hpa.md).

### M7: Pressure, scheduler score and the four-arm run (week 6)
- **Goal:** a kube-scheduler Score plugin (run as a second scheduler) that keeps latency-critical pods off pressured nodes; the four-arm experiment.
- **Done when:** `bench/results/` has p99, SLO-violation minutes, replica-minutes and flaps for: CPU-% HPA, PSI HPA, PSI placement, both, at n = `[X]`, on the bench box and once on GKE.
- **Grady's core:** `scheduler/pkg/pressurescore/score.go`.
- **Agent work:** plugin registration and build, scheduler config, deployment, the four-arm bench script.
- **Hardware:** bench box + GKE for one run.
- **Brief:** [`briefs/M7-pressure-scheduler.md`](briefs/M7-pressure-scheduler.md).

### M8: demo sheets A-01 to A-05 (week 7; shell starts in week 1 as WS-C)
- **Goal:** the static whiteprint drawing set replaying committed traces and result files.
- **Done when:** all five sheets render from files in `bench/results/`, every number links to its file, and the bad results are on the page.
- **Grady's core:** none (he reviews the claims).
- **Brief:** [`briefs/M8-demo-sheets.md`](briefs/M8-demo-sheets.md).

### M9: write-up (week 8)
- **Goal:** `DESIGN.md` results section filled from `bench/results/`, README with limits, resume line with real numbers.
- **Done when:** no `[X]` remains in places that have a result file, and every remaining `[X]` is marked "not measured".
- **Brief:** [`briefs/M9-writeup.md`](briefs/M9-writeup.md).

## Workstreams: what can run in parallel

Each is one fresh session. Folders don't overlap, so they can run at the same time.

| Workstream | Owns | Needs first | Can start |
|---|---|---|---|
| **M0** dev box + layout | `devbox/`, root `Makefile`, folder READMEs | nothing | **now** |
| **WS-B** Terraform GKE + EKS, Helm chart | `infra/terraform/`, `deploy/helm/`, `mk/infra.mk` | nothing | **now** |
| **WS-C** demo page shell with fixture data | `demo/`, `mk/demo.mk` | nothing | **now** |
| **WS-F** bench pipeline (result schema, `make bench`, HdrHistogram output) | `bench/` (not `results/` data), `mk/bench.mk` | nothing | **now** |
| **WS-A** harness: kind, test app, load, faults | `harness/`, `deploy/kind/`, `mk/harness.mk` | M0 (needs the VM) | after M0 |
| **WS-D** Rust agent scaffold | `agent/` except `TODO(grady)` bodies, `mk/agent.mk` | M0 | after M0 |
| **WS-E** Go scaffolds | `collector/`, `adapter/`, `scheduler/` except `TODO(grady)` bodies, `mk/go.mk` | nothing (Go builds on macOS) | **now** |
| **Grady's core** M2 → M3 → M4 → M6 → M7 | the `TODO(grady)` files only | WS-D for M2; WS-E for M4 | after WS-D |

- **Start first, in parallel:** M0, WS-B, WS-C, WS-E, WS-F.
- **Then:** WS-A and WS-D (both need the VM from M0).
- **Then Grady's core sessions**, one at a time, each with an agent tutoring (explain, review, write failing tests, never write the body).
- **Interface contract:** the event and evidence JSON shapes in `DESIGN.md` section 6 are the contract between WS-D, WS-E, WS-C and Grady's core. Change them only in `DESIGN.md` first.

## Log

- 2026-12-20: planning session. Read all ten sources in full, searched newer work and prior art, wrote `docs/`, `DESIGN.md`, this plan and the briefs. Corrected `../PROJECT-IDEAS.md` section 3.2.
- 2026-12-20: WS-F. Wrote `bench/` (schema, `lib/` for hardware info, HdrHistogram merge, bootstrap CI, result writer), E1–E11 stubs that exit 2 naming the missing input, `check-numbers.sh`, `mk/bench.mk`. Self-test passes on macOS; Linux hardware block still to check in the dev VM.
- 2026-12-20: WS-B. Wrote `infra/terraform/{gke,eks}`, `deploy/helm/lantern`, `mk/infra.mk`, `.github/workflows/infra.yml`. `terraform validate`, `tflint`, `helm lint`, `helm template` + kubeconform all pass on the Mac. No `terraform apply` run; GKE/EKS bring-up, `node-kernel.txt` and destroy still need Grady's OK. Component names other workstreams must match: `deploy/helm/lantern/README.md`.
- 2026-12-20: M0. Lima VM `lantern` (Ubuntu 24.04.5, kernel 6.8.0-155-generic, vz, 8 CPU, 16 GiB, repo mounted writable); BTF, PSI, cgroup v2, `bpftool` as root and a kind pod's `cpu.pressure` all pass (`devbox/check-output.txt`). bpf-linker comes from its prebuilt release (cargo install fails on LLVM 18). Docker Desktop kernel 7.0.14-linuxkit also has BTF and PSI (`devbox/docker-desktop-kernel.txt`). Wrote root `Makefile`, `mk/devbox.mk`, `.gitignore`, folder READMEs.
- 2026-12-20: WS-E. Wrote `collector/` (OCB manifest, `lanternprocessor` with agent client, attribute writer, query-time histogram; loadbalancer, gateway and local configs; `smoke.sh`), `adapter/` (custom-metrics-apiserver v1.37.0 provider for `pods/lantern_pressure`, agent scraper), `scheduler/` (`LanternPressure` Score plugin on k8s v1.36.8, second-profile config, kind manifests), `mk/go.mk`, `.github/workflows/go.yml`. `TODO(grady)` stubs: `Decide` returns `unknown`, `signal.Update` returns raw PSI, `Score` returns 50; failing tests for them run with `make go-test-grady`. `make go-build go-test`, `go-vet`, `go-fmt-check`, `go-collector-validate` and `go-collector-smoke` pass on the Mac; the scheduler binary loads the plugin and its config. Not run: `make go-scheduler-kind` (needs the VM) and `make go-images` (Docker daemon was off). `DESIGN.md` section 6 extended: request params and units, `peers` shape, `coverage`/`lossy`, `lantern.runner_up`, `lantern.drivers`, `lantern.agent_outcome`, agent Prometheus metric names; agent port 9464 and labels match WS-B's chart.
- 2026-12-20: WS-C. Wrote `demo/` (sheets A-00 index and A-01 to A-05 as static HTML + inline SVG, `css/sheet.css`, `js/loader.js` reading `results.json` → files by key with `data-src="<key>#<json.path>"` bindings and a SHA-256 in each title block, `js/sheet.js` for the A-02 fault picker, A-04 steps and A-05 cell detail), `demo/fixtures/` (every value `[X]`, `"fixture": true`), `demo/check-a11y.sh`, `mk/demo.mk`, `.github/workflows/demo.yml`. Lighthouse accessibility 100 on all six pages; sheets read with JS off; `bench/check-numbers.sh demo/` flags 0; a throwaway numeric results folder moved the A-02 cloud to the measured verdict and drew the time chain to scale with no code change. Metric paths the demo reads are listed in `demo/README.md` for WS-F/M8 to confirm. Not checked: a real phone, the CI workflow on GitHub.
