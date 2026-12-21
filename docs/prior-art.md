# Prior art and tools for Lantern + Pressure

Researched 2026-12-20 by the planning session. Each project's section says what was read in full and what is unverified. Numbers here are the projects' own claims, not ours.

## The honest summary

- **The gap is smaller than the pitch implied.**
  - Collecting kernel network signals is commodity: OBI (ex-Beyla) exports TCP retransmits and RTT per connection, NetObserv and Retina do drops and DNS, Pixie does retransmits, Coroot reads CPU delay.
  - **DeepFlow (SIGCOMM 2023) already attaches TCP retransmits to traces** on Kubernetes and takes in OTel spans. A human still reads the traces to find the cause.
  - **Coroot** is the closest product: automatic checks per application over time, ML root-cause analysis in the Enterprise edition, no published accuracy method.
  - **PSI as an input is plain Kubernetes now** (kubelet PSI GA in v1.36; Koordinator exports pod PSI). A PSI HPA through prometheus-adapter is a few lines of config.
- **What nobody ships (that we found):**
  - a verdict **per slow span** naming the layer, putting **CPU-scheduler evidence** (run-queue wait, CFS throttling) next to network evidence;
  - a **published confusion matrix** against injected faults;
  - **PSI driving scaling and placement on Kubernetes, with an A/B result** (KEP-5394 taints are yes/no and have no CPU; the Red Hat descheduler evicts; Trimaran scores on utilisation).
- **So the contribution is the measured result, not the plumbing.**

## How we sharpen Lantern (adopted into `DESIGN.md`)

1. **Headline is the scorecard:** confusion matrix over injected faults, against two baselines: a simple rule ("always blame the network when retransmits > 0") and per-service time-series correlation (Coroot style).
2. **Per-request join beats per-service correlation:** show a two-pod case (same service, one pod on a contended node) where per-service correlation gives the wrong answer and the per-span verdict doesn't.
3. **Scheduler and network evidence on the same span:** the uncrowded part.
4. **Pressure A/B:** PSI HPA and PSI score against CPU-% HPA and Trimaran, including the self-throttling trap.
5. **Published overhead budget**, including how much memory the agent needs to hold evidence through the tail-sampling wait (default `decision_wait` is 30 s).

## "Why not just use X?" (short answers)

| X | Short answer |
|---|---|
| DeepFlow | "It puts retransmits on traces, but a human reads them, it covers network not CPU scheduling, and it publishes no accuracy against known faults. I'd cite it as the closest work." |
| OBI / Beyla | "Great for making spans without code changes, and Lantern takes its spans. Its TCP metrics are per flow, not on the span, and it has no verdict." |
| Coroot | "Per-application checks over time and an Enterprise ML analysis. Lantern is per span, open, and scored on injected faults." |
| Pixie, Hubble, Retina, NetObserv | "They collect and show the signals. Lantern joins them to one slow request and names the layer." |
| kubelet PSI / KEP-5394 | "Kubernetes exports PSI and, by design, doesn't act on it, except alpha yes/no taints for memory and IO. Pressure acts on CPU PSI with a graded score and rules out self-throttling." |
| prometheus-adapter + PSI | "That's the plumbing, and I might use it. The work is the signal (baseline, throttle rule, hysteresis) and the measured A/B." |

## Design problems this research found (now in `DESIGN.md`)

- 🟥 **aya can't do full CO-RE from Rust yet.** The Aya FOSDEM 2026 slides say Rust can't yet produce BTF relocations. Loading BTF and applying relocations works, but Rust probes can't portably read fields of kernel structs such as `struct sock` or `task_struct`.
  - Plan: use tracepoints whose records already hold the fields (`tcp:tcp_retransmit_skb`, `sock:inet_sock_set_state`, `sched:sched_wakeup`, `sched:sched_switch`, `skb:kfree_skb` with drop reason), and read throttling and PSI from cgroupfs.
  - Anything that needs a kernel struct field: generated bindings pinned to tested kernels (state it as not portable), or a decision to write that probe in C with libbpf (breaks the two-language rule; Grady decides).
- **Tail sampling** holds traces for its decision wait (30 s by default) and needs all spans of a trace on one collector: a load-balancing tier, the processor after tail sampling, evidence kept at least that long on each node.
- **kind:** all nodes share one kernel, so filter evidence by cgroup and network namespace or the matrix gets polluted; node PSI inside kind is the node container's cgroup, not the host's. Pin kind nodes to CPUs with `docker update --cpuset-cpus`. Final numbers come from the bench box and GKE/EKS.
- **Toxiproxy adds delay in a user-space proxy,** so no kernel retransmits. Use netem or Chaos Mesh for network faults; Toxiproxy only as an "app looks slow" negative control.

---

# Full report


Date: 2026-12-20. Repo stats (stars, license, language, last push) come from the public GitHub REST API, pulled 2026-12-20. Latest releases come from each repo's `releases.atom` feed. A note on what was actually read:

- **Read in full:** READMEs for every repo listed, the DeepFlow SIGCOMM 2023 paper (abstract, intro and production case studies, from a PDF text extract), the Aya FOSDEM 2026 slides (text extract), the Trimaran README, the OTel tail_sampling README, the OCB README, scheduler-plugins `cmd/scheduler/main.go`, and the netobserv `docs/config.md` feature flags.
- **Read as summarized pages:** these docs pages were read through a fetch tool that returns summaries, so treat them as "read, summarized": Coroot AI and inspections docs, OBI metrics and network docs, the OBI v1.0 blog, Pixie data sources, Datadog USM, CNM and Network Analytics docs, the groundcover and Odigos home pages, KEP-4205, and the Kubernetes PSI blog of 2026-12-01.
- **UNVERIFIED** marks claims that rest only on search snippets or memory.

---

## 0. Bottom line (read this first)

**The gap is smaller than the pitch implies, for three reasons:**

1. **Collecting the kernel signals is commodity.** Retransmits, RTT, DNS latency and drops are already exported by OBI/Beyla (`obi.stat.tcp.retransmits` per connection, `obi.stat.tcp.rtt`), netobserv (`ENABLE_RTT`, `ENABLE_PKT_DROPS`, `ENABLE_DNS_TRACKING`), Retina (`dropreason`, `dns` plugins), Pixie, Coroot and Datadog CNM. CPU delay is covered by Coroot, which reads it through delay accounting (netlink).
2. **"Attach kernel network evidence to traces" was published in 2023.** DeepFlow's SIGCOMM paper says kernel space "enables DeepFlow to retrieve network metrics, such as TCP retransmissions, and attach them to traces." It also builds network spans per hop and ingests third-party OTel spans.
3. **"Name the root cause automatically" exists commercially.** Coroot's built-in inspections claim to "automatically identify over 80% of issues". Its ML-based RCA (Enterprise, or Coroot Cloud with 10 free investigations a month) walks the dependency graph. Datadog CNM links a network flow to the APM traces of the services involved.

On top of that, PSI as a signal is now plain Kubernetes. KubeletPSI is GA in v1.36, so per-pod PSI is in the Summary API and in `container_pressure_*` on `/metrics/cadvisor`. Koordinator's koordlet has exported `container_psi` and `pod_psi` since v1.1.

**What nobody in this list does (the real gap), as far as I read:**

- **A per-request verdict on an OTel span from a fixed set of layers,** with CPU-scheduler evidence (run-queue wait, CFS throttling) next to network evidence (retransmit, DNS, conntrack). Examples: `network.retransmit`, `dns`, `conntrack`, `cpu.runqueue`, `cpu.throttle`, `app`.
  - DeepFlow attaches network metrics; the operator still "traverse[s] the traces and inspect[s]" (its own case study).
  - Coroot's inspections are per-application time series, not per-span (the docs imply this; not stated outright).
  - OBI emits the span and the retransmit counter separately. Its docs and v1.0 post say nothing about attaching either to spans.
- **A published accuracy number for the attribution.** None of DeepFlow (production anecdotes: 71 anomalies, "hours to minutes"), Coroot ("over 80%", no method), Datadog or groundcover publish a confusion matrix against injected faults.
- **PSI as the actuator, with a measured result.** I found no open-source HPA metrics adapter, KEDA scaler or scheduler Score plugin driven by PSI.
  - GitHub repo search for "psi autoscaler", "psi hpa" and "psi keda" returns only unrelated course repos (PSI5120).
  - Trimaran uses CPU and memory utilization only.
  - The Kubernetes PSI blog (2026-12-01) treats PSI as diagnostic only and warns against a universal threshold.
  - Meta's senpai and oomd act on PSI, but at the host and cgroup level (memory sizing, OOM kill), not in Kubernetes HPA or scheduling.

**Ways to sharpen Lantern's distinct contribution (recommended):**

1. **Make the scorecard the headline, not the agent.**
   - Inject each fault class with known ground truth, n per class: netem loss, DNS delay, conntrack table full, CPU hog on the node, CFS quota too low, a slow app handler, plus a "no fault" baseline.
   - Report a confusion matrix of verdict against truth, per-class precision and recall, and an "unknown" rate.
   - Compare against two baselines: (a) a dumb rule "slow span and any retransmit in the window = network", and (b) the per-service time-series approach Coroot uses, made by joining by pod and minute instead of by request.
   - This is the one artifact none of the prior art has, and it is what quant and infra interviewers respect.
2. **Join per request, not per pod or per minute, and show why it matters.**
   - The 5-tuple + pid/tid + time-window join is the core. Lantern's claim is that the window is the span's own [start, end] on the span's own socket and thread.
   - Show a case where pod-level correlation gives the wrong answer: two pods on a node, one with loss and one CPU-starved. The per-request join separates them; per-pod time-series correlation blurs them.
3. **Cover cross-layer evidence on one span: scheduler plus network.**
   - DeepFlow and OBI are network-centric, and Coroot's CPU delay is a per-container counter.
   - Putting `sched_wakeup` → `sched_switch` run-queue latency for the handling thread, and CFS throttled time for the cgroup, inside the same span window as retransmits is the uncrowded part. It also produces the confusing faults, like throttling that looks like network latency, which make the confusion matrix interesting.
4. **Close the loop with PSI and measure it against CPU-utilization HPA.**
   - Do an A/B on the same load trace: HPA on CPU% vs HPA on pod `cpu.some avg10` (or the raw `total` delta), plus Score plugin on vs off.
   - Report p99 latency, replica-minutes and time to recover, with n runs and confidence intervals.
   - Bonus: use kernel PSI triggers (poll() on `cpu.pressure` with a threshold) for event-driven signals instead of 10 s scrapes, and measure the reaction time difference.
5. **Publish an overhead budget, measured.**
   - Report CPU % per node, extra p99 latency and memory, as a function of request rate and of evidence ring-buffer size (it must hold at least the tail-sampling `decision_wait`, default 30 s).
   - DeepFlow reports "no more than 7%" overhead; give Lantern's own number from `bench/`.

**Crisp answer to "why not just use DeepFlow, OBI or Coroot?"** (honest version):

> "They collect the same kernel signals, and DeepFlow even attaches retransmits to traces. But they leave the verdict to a human, or produce it per service per minute, and none publishes how often its root cause is right. Lantern is the narrow piece: a per-span verdict from a fixed set of layers, including CPU-scheduler causes the network tools don't see, scored against injected faults with a confusion matrix. If I were deploying for real, I'd use OBI for the spans and put Lantern's join as a collector processor on top."

---

## 1. Pixie (px.dev)

- **What it does:** observability for Kubernetes apps. eBPF "auto-telemetry" collects full-body requests, resource and network metrics and profiles. All data is stored and queried in-cluster (edge compute) through the Pythonic PxL language. Use cases from the README:
  - Network monitoring, including "A Map of TCP drops and TCP retransmits across your cluster"
  - DNS flow
  - Service latency and "Sample of the slowest requests"
  - DB query profiling
  - Continuous profiling
  - Distributed bpftrace deployment
  - Dynamic Go logging
- **Repo facts:**
  - Language: C++ (with Go)
  - License: Apache-2.0
  - Stars: 6,567
  - Last push: 2026-11-09
  - Latest Vizier release: v0.14.16-pre (2026-07-13)
  - CNCF Sandbox, contributed by New Relic in 2021
- **How it collects:** eBPF. The data-sources page does not name the hook types.
- **Joins kernel events to traces/spans?** No. Pixie captures its own protocol-level requests, not OTel spans. Its data-sources docs say nothing about joining with OTel traces. (An OTel export plugin exists per my memory; UNVERIFIED.)
- **Names a root-cause layer?** No. It is query-driven: the operator writes or uses PxL scripts.
- **PSI?** Not mentioned.
- **Lantern vs Pixie:** Pixie is an in-cluster data platform with a query language. Lantern is a per-span verdict on OTel traces you already have. Pixie shows retransmit maps; Lantern says "this slow span was the network".
- **Reuse:** the idea of a distributed bpftrace deployment, useful for prototyping probes before writing them in aya. Pixie's PxL TCP-retransmit scripts are good references for hook choice.
- **"Why not Pixie?"** "Pixie shows me retransmits per pod pair and the slowest requests, but I still eyeball the join. Lantern joins per request and emits a verdict into my existing OTel pipeline. Pixie also runs its own storage engine in-cluster, while Lantern rides the collector I already run."
- **Sources:** https://github.com/pixie-io/pixie · https://docs.px.dev/about-pixie/data-sources/

## 2. Cilium Hubble

- **What it does:** "fully distributed networking and security observability platform" built on Cilium and eBPF. It answers questions such as: is a failure DNS? Is it L4 or L7? What is the rate of unanswered TCP SYNs? It provides a service dependency graph, flow visibility, HTTP, DNS and TCP metrics, and network-policy verdicts.
- **Repo facts:**
  - Language: Go (Makefile shown)
  - License: Apache-2.0
  - Stars: 4,416
  - Last push: 2026-12-18
  - Release: v1.20.5 (2026-12-07)
- **How it collects:** Cilium datapath eBPF programs (tc/XDP and socket level) emit flow events. It requires Cilium as the CNI.
- **Joins to spans?** Not in the README. Whether Hubble L7 flows carry trace IDs or exemplars is UNVERIFIED (my search found nothing).
- **Root-cause layer?** Partly, by design: it classifies flows (dropped, policy-denied, L4 vs L7 errors), but per flow, not per OTel span.
- **PSI?** No.
- **Lantern vs Hubble:** Hubble is tied to the CNI and network-only. Lantern should work on any CNI, including kind's default kindnet, and adds CPU-scheduler causes.
- **Reuse:** Hubble's drop-reason taxonomy and its "is it DNS / L4 / L7" framing are good models for the verdict enum.
- **"Why not Hubble?"** "It requires Cilium as the CNI and only sees the network. Half of my fault classes are CPU (throttling, run-queue), which Hubble can't see, and its flows aren't joined to OTel spans."
- **Sources:** https://github.com/cilium/hubble

## 3. Tetragon

- **What it does:** "eBPF-based Security Observability and Runtime Enforcement". It covers process exec and exit, syscall and I/O activity, and generic kprobe, tracepoint and uprobe events through the TracingPolicy CRD, with Kubernetes identity enrichment.
- **Repo facts:**
  - Language: C (BPF) and Go
  - License: Apache-2.0
  - Stars: 5,321
  - Last push: 2026-12-20
  - Latest: v1.9.0-pre.0 (2026-10-30)
- **How it collects:** kprobes, tracepoints and uprobes, configured by policy, with in-kernel filtering. It can also enforce, for example by killing a process.
- **Joins to spans / root cause / PSI?** No, no, no. It is security-focused.
- **Lantern vs Tetragon:** different goal (security events and enforcement).
- **Reuse:**
  - The TracingPolicy design shows how to make probes configurable without recompiling.
  - Its Kubernetes enrichment pipeline (pid → container → pod) solves a problem Lantern must also solve.
- **"Why not Tetragon?"** "It's a security event engine. I could attach a kprobe on `tcp_retransmit_skb` through a TracingPolicy, but I'd still need the span join, the verdict logic and the scoring, and that's the project."
- **Sources:** https://github.com/cilium/tetragon

## 4. Parca / parca-agent

- **What it does:** an always-on sampling profiler using eBPF. It captures user and kernel stacks 19 times per second and builds pprof. It exports to the Parca server or as OTLP profiles. Requires kernel 5.3+ with BTF. Many languages are supported, and it now handles GPU and NVTX spans.
- **Repo facts:**
  - Language: Go
  - License: Apache-2.0
  - Stars: 755
  - Last push: 2026-12-14
  - Release: v0.52.1 (2026-12-09)
- **How it collects:** perf-event sampling and eBPF stack unwinding.
- **Joins to spans?** It exports OTLP profiles with resource attributes. Per-span profile linking is not claimed in the README.
- **Root cause / PSI?** No, no.
- **Lantern vs Parca:** Parca answers "which code was on-CPU". Lantern answers "was the request waiting off-CPU, and on what". They are complementary: Lantern's `app` verdict could hand off to a profiler.
- **Reuse:** Parca's OTLP-profiles resource-attribute conventions, and its pid → pod metadata approach.
- **"Why not Parca?"** "A profiler shows where CPU went. Most tail latency here is time off-CPU: run-queue, throttle, network wait. A profiler doesn't see that, or names it ambiguously."
- **Sources:** https://github.com/parca-dev/parca-agent

## 5. Coroot and coroot-node-agent (the strongest product-level overlap)

- **What it does:** "Open-source observability augmented with actionable insights."
  - eBPF metrics, logs, traces and profiles with zero instrumentation
  - Service map
  - Predefined inspections that audit each app; "Coroot can automatically identify over 80% of issues"
  - On an SLO breach it sends "a single alert that includes the results of all relevant inspections"
  - Deployment tracking and cost monitoring
- **AI RCA:**
  - Coroot follows the dependency graph from the affected service and compares telemetry with the anomaly using ML, not LLMs.
  - An LLM only summarizes afterwards ("Explain with AI"). The docs say LLMs aren't very effective at RCA itself.
  - It is in Coroot Enterprise (from $1 per CPU core per month), or in Community Edition through Coroot Cloud with 10 free investigations a month.
  - No accuracy evaluation is published on the pages read.
  - The worked example names a service (a Java app with GC pauses), not a layer taxonomy.
- **Repo facts:**
  - coroot: Go, Apache-2.0, 8,056 stars, release 1.30.3 (2026-12-18)
  - coroot-node-agent: Go, Apache-2.0 (BPF code GPL-2.0), 438 stars, release 1.38.5 (2026-12-18)
- **How the node agent collects:**
  - eBPF on kprobes and tracepoints (requires `CONFIG_BPF_EVENTS`, kernel 4.16+), tracing TCP connect and listen, connection errors and network latency. The RHEL 7 notes list "TCP connections, listening sockets, retransmits" as working.
  - Delay accounting through netlink gives `container_resources_cpu_delay_seconds_total` (CPU wait).
  - OOM-kill tracing, log pattern mining on the node, and cloud metadata.
  - eBPF L7 tracing (HTTP, Postgres, MySQL, Redis, Mongo, Memcached) exported as OTel spans. The docs say they "may not provide complete traces".
- **Joins kernel events to spans?** Not per span, as far as the docs read show. Inspections are per-application metric checks: the docs say "checking metrics against thresholds" in an app context, and the per-request scope is my inference.
- **Names a root-cause layer?** Partly. Inspection categories (CPU, Memory, Storage, Network RTT, Instances, and so on) act as a per-app layer checklist. The Enterprise RCA names a culprit service and its findings.
- **PSI?** Not in the README or the pages read. It uses delay accounting instead (UNVERIFIED whether PSI is collected anywhere).
- **Lantern vs Coroot:**
  - Coroot is per service per time window. Lantern is per request (span), with scheduler causes joined at thread granularity.
  - Coroot does not publish accuracy; Lantern's scorecard is the differentiator.
  - Coroot does not drive autoscaling or scheduling.
- **Reuse:**
  - Coroot's blog posts on eBPF portability and delay accounting, and its node-agent kprobe choices (Apache and GPL code; read for ideas, and keep license hygiene if copying BPF code: GPL-2.0).
  - Coroot also makes a good baseline in the scorecard: per-app time-series correlation.
- **"Why not Coroot?"** "Coroot is the closest product. It already checks CPU, network and DNS per service when an SLO breaks, and its Enterprise RCA ranks causes. Lantern differs in three ways: the verdict is per request, scheduler evidence is joined at the thread level, and it publishes a confusion matrix against injected faults. Coroot claims 80% without a method. Lantern also feeds PSI back into scaling, which Coroot doesn't."
- **Sources:** https://github.com/coroot/coroot · https://github.com/coroot/coroot-node-agent · https://docs.coroot.com/ai/overview · https://docs.coroot.com/inspections/overview · https://docs.coroot.com/tracing/ebpf-based-tracing

## 6. Odigos

- **What it does:** per its marketing and search results, an Apache-2.0 project that auto-instruments apps with eBPF and OpenTelemetry on Kubernetes and VMs. Odigos contributed to OBI. The home page now emphasizes capturing function values without redeploys and an agent demo. It names no RCA feature and has no GitHub link.
- **Repo facts:** `github.com/odigos-io/odigos` returns **HTTP 404** as of 2026-12-20 (API and web). A third-party page listed ~3.7k stars and Go. The current open-source status is **UNVERIFIED**: the repo may have been made private, moved or renamed. A related repo, `odigos-io/opentelemetry-go-instrumentation` (299 stars, C, last push 2026-08-30), still exists.
- **Joins kernel evidence / RCA / PSI?** Nothing found.
- **Lantern vs Odigos:** Odigos produces spans. Lantern consumes spans and adds kernel verdicts.
- **"Why not Odigos?"** "It's a span producer, like OBI. Lantern sits after the span producer."
- **Sources:** https://odigos.io/ · https://opentelemetry.io/blog/2025/obi-announcing-first-release/

## 7. Grafana Beyla / OpenTelemetry eBPF Instrumentation (OBI): the biggest technical overlap

- **What it does:** zero-code eBPF auto-instrumentation that produces OTel spans and RED metrics for HTTP/S, gRPC, SQL, Redis, Kafka and Mongo in many languages.
  - Beyla was donated to OTel as OBI, and Beyla now vendors OBI.
  - OBI v1.0.0 shipped in 2026 (one source says 2026-10-30).
  - It propagates W3C traceparent, and can do it at the network level for some protocols.
  - It can run embedded in the Collector as a receiver, on its own v0 release line.
- **Repo facts:**
  - OBI: Go, Apache-2.0, 655 stars, last push 2026-12-20, latest tag `collector/v0.15.3` (2026-12-11)
  - Beyla: Go, Apache-2.0, 2,168 stars, v3.47.0 (2026-12-18)
  - Requires kernel 5.8+ with BTF (or RHEL 4.18 build 348+)
- **Kernel signals it already exports** (OBI metrics docs):
  - `obi.stat.tcp.rtt` (histogram)
  - `obi.stat.tcp.retransmits` (counter, "per connection")
  - `obi.stat.tcp.failed.connections` (with reason)
  - `obi.stat.tcp.io`
  - `obi.network.flow.bytes` and `obi.network.flow.packets`
  - The v1.0 post: "network measurements such as TCP retransmissions and failed connections".
  - No DNS latency, OS run-queue or CFS throttling. The closest is Go's `go.schedule.duration`, which is goroutine-level.
- **Joins kernel events to spans?** **Not documented.** The metrics and spans are separate signals in the docs read.
- **Root cause / PSI?** No, no.
- **Lantern vs OBI:** OBI has the span and the connection in the same process, so it could add span attributes. That is the honest threat.
  - Lantern's defensible scope: (a) work with spans from any SDK, not only OBI's; (b) add DNS, conntrack, run-queue and CFS throttle; (c) emit a verdict; (d) score it.
- **Reuse:**
  - Use OBI (or the OTel demo with SDKs) as the span source in the demo.
  - Copy its metric naming (`obi.stat.*`) style for `lantern.*` attributes.
  - Its kernel-test-on-QEMU setup (`internal/testgenerated/vm`) is a model for testing probes across kernels.
- **"Why not OBI?"** "OBI is the span producer I'd use. It already counts retransmits per connection, but as a metric. Nobody looks at that metric for the one slow request. Lantern is the join plus the verdict plus the scorecard, and it covers CPU-scheduler causes that OBI doesn't collect. Ideally the join lands upstream as an OBI or collector feature; I built it standalone to measure attribution accuracy first."
- **Sources:**
  - https://github.com/grafana/beyla
  - https://github.com/open-telemetry/opentelemetry-ebpf-instrumentation
  - https://opentelemetry.io/docs/zero-code/obi/metrics/
  - https://opentelemetry.io/docs/zero-code/obi/network/
  - https://opentelemetry.io/blog/2026/obi-v1-release/
  - https://opentelemetry.io/docs/zero-code/obi/distributed-traces/

## 8. Inspektor Gadget

- **What it does:** "set of tools and framework for data collection and system inspection on Kubernetes clusters and Linux hosts using eBPF". It packages eBPF programs as OCI images ("Gadgets"), enriches kernel data with Kubernetes and container metadata, and supports WASM post-processing. It runs as a CLI, client-server, API, or an embeddable Go library.
- **Repo facts:**
  - Language: C and Go
  - License: Apache-2.0
  - Stars: 2,996
  - Release: v0.59.1 (2026-12-11)
- **How it collects:** any eBPF program inside a gadget. The catalog includes tracing gadgets such as trace_open; trace_dns and tcp-retransmit-style gadgets exist per my memory (UNVERIFIED by a full read).
- **Joins to spans / RCA / PSI?** No, no, no.
- **Lantern vs Inspektor Gadget:** IG is an ad-hoc, on-demand inspection toolkit. Lantern is always-on with a join and a verdict.
- **Reuse:** gadget sources are reference probes for DNS and retransmit hooks. `kubectl debug node` plus `ig` is a handy way to sanity-check Lantern's probes against an independent tool.
- **"Why not IG?"** "It's a great toolbox for a human during an incident. Lantern automates the join and the decision for every slow span."
- **Sources:** https://github.com/inspektor-gadget/inspektor-gadget

## 9. kubectl-trace / bpftrace

- **What it does:** a kubectl plugin that schedules bpftrace programs as Jobs on nodes or pods.
- **Repo facts:**
  - Language: Go
  - License: MIT
  - Stars: 2,188
  - Last push: 2026-04-16
  - **Last release: v0.1.2 (2021-07-13), so effectively dormant.**
- **Join / RCA / PSI:** none.
- **Reuse:** bpftrace one-liners to prototype and validate each probe, for example `tracepoint:tcp:tcp_retransmit_skb` and `sched:sched_wakeup`/`sched_switch`, before writing them in aya. Use them as an independent oracle in tests: compare Lantern's counts with bpftrace's counts under the same fault.
- **"Why not bpftrace?"** "bpftrace is how I prototyped. It's a one-shot script, not an always-on agent with a join to spans and a scored verdict."
- **Sources:** https://github.com/iovisor/kubectl-trace

## 10. DeepFlow: the closest academic prior art

- **What it does:** zero-code eBPF metrics, distributed tracing, request logs and profiling, with a ClickHouse-backed server and "SmartEncoding" tags. It can serve as a backend for Prometheus, OTel and SkyWalking.
  - SIGCOMM 2023 paper: "Network-Centric Distributed Tracing with DeepFlow: Troubleshooting Your Microservices in Zero Code."
- **Repo facts:**
  - Language: Go (agent in Rust, per my memory; UNVERIFIED)
  - License: Apache-2.0
  - Stars: 4,341
  - Release: 7.2.4 (2026-11-12)
  - Community, Enterprise and Cloud editions
- **How it collects (from the paper):**
  - kprobes and tracepoints on syscall enter and exit for ingress and egress messages
  - uprobes and uretprobes for things like SSL
  - NIC-side capture
  - Per message it records a global socket ID, the 5-tuple and the TCP sequence.
- **Joins kernel events to spans? Yes, network ones.**
  - The paper says it can "retrieve network metrics, such as TCP retransmissions, and attach them to traces".
  - It builds network spans hop by hop.
  - It assembles traces by implicit context propagation (thread, TCP sequence and similar), with no header injection.
  - It "can incorporate spans" from OpenTelemetry.
  - It correlates traces with metrics through tags.
- **Names a root-cause layer?** **No, not automatically.**
  - Case studies: operators "traverse the traces and inspect" (an ARP storm traced to a faulty physical NIC; a bad Nginx ingress pod found in 15 minutes).
  - The motivation stat: customers report "network infrastructure is the root cause of 47.3% of performance issues".
  - Evaluation: overhead "no more than 7%", and 71 anomalies at 26 companies. There is no attribution-accuracy matrix.
- **CPU scheduler causes?** Not in the parts read. DeepFlow profiles OffCPU, but a per-span run-queue or throttle verdict isn't described. **PSI?** No.
- **Lantern vs DeepFlow:**
  - DeepFlow = network evidence on traces, read by a human.
  - Lantern = a per-span automated verdict, including CPU-scheduler and cgroup causes, scored on injected faults, and fed into scaling.
  - Lantern is also much smaller: it rides an existing OTel pipeline instead of replacing the tracing backend.
- **Reuse:**
  - The TCP-sequence-based association idea, for matching a client span's socket to kernel events.
  - The "47.3% network" motivation stat (cite with source).
  - Its overhead method: per-hook overhead measurement (Fig. 13).
  - **Cite this paper in DESIGN.md as the main related work.**
- **"Why not DeepFlow?"** "DeepFlow showed in 2023 that you can put retransmits on traces, and I cite it. But it hands the trace to a human, it's network-centric, and its evaluation is production anecdotes plus overhead. Lantern asks a narrower question: given one slow span, can a rule engine name the layer, including CPU throttling and run-queue, and how often is it right? I answer that with a confusion matrix over injected faults."
- **Sources:**
  - https://github.com/deepflowio/deepflow
  - https://doi.org/10.1145/3603269.3604823 (PDF mirror read: https://mmlab.snu.ac.kr/wp-content/uploads/2025/06/5BSIGCOMM27235D20Network-Centric20Distributed20Tracing20with20DeepFlow20Troubleshooting20Your20Microservices20in20Zero20Code-20250609-073054.pdf)
  - Related, title or snippet only (UNVERIFIED): Nahida, "In-Band Distributed Tracing with eBPF" (arXiv 2311.09032); "Model Discovery for Virtual Chaos Engineering with Incomplete Tracing: An eBPF Study" (arXiv 2611.23313)

## 11. Kepler

- **What it does:** a Prometheus exporter for energy use per container, pod and node.
- **Repo facts:**
  - Language: Go
  - License: Apache-2.0
  - Stars: 1,629
  - Release: release-v0.14.3 (2026-12-04)
- **Join / RCA / PSI:** none. **Not relevant**, except as an example of a per-node Kubernetes exporter with a Helm chart.
- **Sources:** https://github.com/sustainable-computing-io/kepler

## 12. Retina (Microsoft)

- **What it does:** a cloud-agnostic Kubernetes network observability platform. It provides eBPF metrics through plugins (`dropreason`, `packetforward`, `linuxutil`, `dns`, `packetparser`) and on-demand packet captures. It supports Linux and Windows and exports Prometheus metrics, and can run with or without Hubble.
- **Repo facts:**
  - Language: Go
  - License: MIT
  - Stars: 3,198
  - Release: v1.3.6 (2026-12-16)
  - Known limitation: `packetparser` overhead on nodes with 32+ cores
- **Join to spans / RCA / PSI?** No, no, no.
- **Reuse:** the `dropreason` plugin is a reference for kernel drop-reason hooks, useful for the conntrack and drop verdicts. Its high-core-count caveat is a warning for Lantern's overhead budget.
- **"Why not Retina?"** "Network metrics and pcap per node and pod. No span join, no CPU causes."
- **Sources:** https://github.com/microsoft/retina

## 13. NetObserv eBPF agent (Red Hat)

- **What it does:** collects and aggregates all ingress and egress flows on a host (kernel 5.8+). It runs as a DaemonSet driven by the Network Observability Operator and exports to flowlogs-pipeline (gRPC, Kafka or direct).
  - Optional features: `ENABLE_RTT`, `ENABLE_PKT_DROPS` ("packet drops eBPF hook"), `ENABLE_DNS_TRACKING` (computes DNS latency), packet capture, OpenSSL uprobes.
  - It uses TC/TCX hooks, which need `NET_ADMIN`.
  - Per a Red Hat article (title and snippet only), RTT comes from a fentry on `tcp_rcv_established()` reading smoothed RTT.
- **Repo facts:**
  - Language: C and Go
  - License: Apache-2.0
  - Stars: 216
  - Release: v2.0.3-community (2026-12-01)
- **Join to spans / RCA / PSI?** No, no, no.
- **Reuse:** the hook choices for RTT, drops and DNS latency are directly relevant reference C code. Do not copy it: core probes are Grady's own work.
- **Sources:** https://github.com/netobserv/netobserv-ebpf-agent · https://github.com/netobserv/netobserv-ebpf-agent/blob/main/docs/config.md · https://developers.redhat.com/articles/2024/02/27/network-observability-using-tcp-handshake-round-trip-time (snippet only)

## 14. Caretta (groundcover)

- **What it does:** a lightweight service dependency map from eBPF, shown in Grafana with bundled VictoriaMetrics. Requires kernel 4.16+ with CO-RE.
- **Repo facts:**
  - Language: Go
  - License: Apache-2.0
  - Stars: 2,081
  - **Last push and release: 2025-03-17 (v0.0.17), so dormant.**
- **Join / RCA / PSI:** none.
- **Sources:** https://github.com/groundcover-com/caretta

## 15. groundcover (commercial)

- **What it does:** a BYOC observability platform: an "adaptive eBPF sensor" inside your VPC with OTel support, traces, and "Investigations", a "structured workspace for root cause analysis".
- **License:** proprietary (no license is stated on the home page; the product is commercial).
- **Join kernel to spans / RCA details / PSI:** not stated on the page read (UNVERIFIED).
- **"Why not groundcover?"** "A closed SaaS-style product. Its RCA is a workspace for humans. I can't inspect or score its attribution."
- **Sources:** https://www.groundcover.com/

## 16. Datadog USM and Cloud Network Monitoring (formerly NPM, closed product)

- **USM:** RED metrics for services without code changes, shown in APM views (`universal.http.server/client`). The docs page read doesn't name eBPF (it's well known that system-probe uses eBPF; that detail is UNVERIFIED from the page read).
- **CNM Network Analytics:**
  - TCP retransmits, RTT (smoothed), jitter, established and closed connections, resets, refusals, timeouts, and host or network unreachable (Agent 7.68+).
  - It has a DNS page.
  - **A sidepanel "Traces" tab shows APM traces associated with a selected network flow.** That is flow → traces, not a per-request verdict.
- **Root cause:** the CNM pages don't describe an automatic RCA (Watchdog RCA exists across Datadog; its coverage of kernel causes is UNVERIFIED).
- **Agent license:** the datadog-agent repo is Apache-2.0 per my memory (UNVERIFIED; the API rate limit was hit).
- **"Why not Datadog?"** "Datadog links a flow to the traces of the services involved. Lantern goes the other way and narrower: from one slow span to its own socket and thread evidence, with a verdict, open source, scored, and with no per-host bill."
- **Sources:** https://docs.datadoghq.com/universal_service_monitoring/ · https://docs.datadoghq.com/network_monitoring/cloud_network_monitoring/ · https://docs.datadoghq.com/network_monitoring/cloud_network_monitoring/network_analytics/

---

## 17. PSI sources (Pressure: the input side is now commodity)

- **Kernel PSI:**
  - `/proc/pressure/{cpu,memory,io}` and per-cgroup `cpu.pressure`, `memory.pressure` and `io.pressure` (cgroup v2), each with `some` and `full` lines (avg10, avg60, avg300 and a `total` in microseconds).
  - Needs kernel 4.20+ and `CONFIG_PSI=y`. Some distros need `psi=1` on the kernel command line.
  - **Triggers:** you can register thresholds and get woken through `poll()`. This is a real advantage over scraping.
- **KEP-4205 / KubeletPSI:**
  - The kubelet exposes node and pod PSI in the Summary API (`/stats/summary`, `.pods[].cpu.psi`).
  - It also exposes `container_pressure_{cpu,memory,io}_{stalled,waiting}_seconds_total` on `/metrics/cadvisor`.
  - Beta in v1.34; **GA in v1.36, with the feature gate locked to true**. Needs cgroup v2 and runc ≥ 1.2.0.
  - "Phase 2" (using PSI for eviction and similar) was split into a separate KEP on 2025-06-10.
- **node_exporter:** the `pressure` collector exposes `/proc/pressure/*`, but only at node level.
- **cAdvisor:** source of the `container_pressure_*` metrics above (the cAdvisor docs page itself was not read).
- **Koordinator koordlet:** exports `container_psi` and `pod_psi` gauges, plus `container_cpi`, since v1.1 (from pkg.go.dev, search-level read). Known issues: koordlet using ~240 MB with PSI/CPI on (#1046), and "only supports cpu.pressure in cgroup root" (#2002). Both are snippet-level, UNVERIFIED in detail.
- **Meta below:**
  - "interactive tool to view and record historical system data", including PSI and cgroup2 hierarchy
  - Rust, Apache-2.0, 2,558 stars
  - Last release v0.11.0 (2025-09-24); active pushes (2026-12-19)
  - **Reuse:** a Rust reference for reading cgroup2 and PSI files.
- **Implication for Pressure:** don't spend effort on *exporting* PSI; KubeletPSI already does it. Lantern's agent may still read cgroup PSI directly for two reasons:
  - (a) raw `total` deltas at sub-second resolution and PSI triggers, versus scraped avg10
  - (b) joining the PSI of the span's cgroup into the verdict
- **Sources:**
  - https://github.com/kubernetes/enhancements/tree/master/keps/sig-node/4205-psi-metric
  - https://kubernetes.io/docs/reference/instrumentation/understand-psi-metrics/
  - https://kubernetes.io/blog/2026/05/12/kubernetes-v1-36-psi-metrics-ga/
  - https://kubernetes.io/blog/2026/12/01/using-psi-to-diagnose-kubernetes-resource-contention/
  - https://github.com/prometheus/node_exporter
  - https://github.com/facebookincubator/below
  - https://github.com/koordinator-sh/koordetector (snippet)
  - https://www.kernel.org/doc/Documentation/accounting/psi.rst

## 18. PSI-based actuators (the "Pressure" output side): little open prior art

- **Meta senpai:**
  - Uses PSI and cgroup2 `memory.high` to apply "just enough memory pressure" to find the working set; memory sizing, not scaling.
  - Python, **GPL-2.0**, 349 stars, last push 2024-02-12 (dormant).
- **Meta oomd:**
  - A userspace OOM killer that "leverages PSI and cgroupv2" and takes plugin-configured actions before a kernel OOM. Meta reports that 30-minute host lockups went away.
  - C++, **GPL-2.0**, 2,062 stars, active (2026-12-18).
  - systemd-oomd descends from it (memory; UNVERIFIED here).
- **Meta resctl-demo / resctl-bench:**
  - A demo and benchmark of resource control (cgroup2, PSI, io.cost and others) with a latency-sensitive workload simulator.
  - Rust, Apache-2.0, 172 stars, last push 2026-11-20.
  - **Reuse:** its methodology (reproduce contention with a realistic latency-sensitive workload, then report) is a template for Pressure's A/B bench.
- **PSI HPA, KEDA scaler or adapter:** **none found** (GitHub repo search, 2026-12-20). The route is a few lines of prometheus-adapter config on `container_pressure_cpu_waiting_seconds_total`, so **the plumbing is not novel; the evaluation is.** Say this out loud in interviews.
- **Koordinator:**
  - A QoS-based co-location scheduler (latency-sensitive plus batch): load-aware scheduling, a descheduler, and interference detection that "dynamically detect[s] resource contention, including CPU scheduling, memory allocation delay, network, disk IO delay".
  - The C-Koordinator paper (arXiv 2507.18005, title and snippet only) does CPI-based interference prediction.
  - Go, Apache-2.0, 1,796 stars, v1.8.0 (2026-04-16).
  - **This is the closest "kernel contention signal → placement" system.** Whether its load-aware scheduler scores on PSI is UNVERIFIED; the docs read say only "node load more balanced".
- **Trimaran (kubernetes-sigs/scheduler-plugins):**
  - TargetLoadPacking: CPU utilization target. LoadVariationRiskBalancing: mean plus variance of CPU and memory. LowRiskOverCommitment: limits versus actual utilization.
  - Metrics come through load-watcher (Metrics Server, Prometheus or SignalFx). **No PSI.**
  - The docs warn against enabling more than one at once.
- **Crane (gocrane):**
  - FinOps; prediction-driven EffectiveHPA; a load-aware scheduler on actual utilization; QoS interference detection.
  - Go, Apache-2.0, 2,071 stars, **last push 2024-12-20, last release v0.10.1 (2023-11-30), so dormant.**
- **Volcano:** batch and AI scheduler, Go, Apache-2.0, 6,174 stars, v1.16.1. Not load or PSI focused (README not read in depth).
- **Lantern vs these:** Trimaran and Crane score on utilization, and Koordinator collects PSI and CPI for QoS and interference. Pressure's claim must be narrow and measured: "scoring and scaling on pod-level CPU stall beats utilization on p99 under noisy-neighbor and throttle faults, by X at n runs". Leaving out Trimaran or Koordinator would look like you didn't know them, so name both.
- **"Why not Trimaran or Koordinator?"** "Trimaran scores on CPU utilization, and the Kubernetes PSI blog shows a node at 50% utilization with 99.6% CPU pressure. Utilization hides contention. Koordinator does collect PSI and CPI, inside a big co-location system. Pressure is a minimal Score plugin plus an HPA metric I can A/B against Trimaran's TargetLoadPacking on the same trace. The result is the contribution, not the plumbing."
- **Sources:**
  - https://github.com/facebookincubator/senpai
  - https://github.com/facebookincubator/oomd
  - https://github.com/facebookexperimental/resctl-demo
  - https://github.com/kubernetes-sigs/scheduler-plugins/blob/master/pkg/trimaran/README.md
  - https://koordinator.sh/docs/architecture/overview
  - https://github.com/gocrane/crane
  - https://github.com/volcano-sh/volcano
  - https://arxiv.org/abs/2507.18005 (snippet)

---

## 19. Reusable libraries and tools

### aya (Rust eBPF)
- **Repo facts:** Rust, MIT or Apache-2.0, 4,970 stars, last push 2026-12-20. The latest crate tag seen is aya-log-ebpf v0.3.0 (2026-10-30).
- **Program and map support:** it supports KProbe, TracePoint, RawTracePoint, BtfTracePoint, FEntry, FExit, SockOps, SchedClassifier and CgroupSkb (from `aya/src/programs/mod.rs`), and both **RingBuf** and PerfEventArray maps (from `maps/mod.rs`). aya-log now uses ring buffers (FOSDEM 2026).
- **Important caveat (FOSDEM 2026 slides, read):**
  - "Done: Aya is able to load BTF from the program and perform the relocations against kernel's BTF."
  - "**To do: Rust is not (yet) able to produce BTF relocations.**"
  - So CO-RE *field-offset* relocations for kernel structs (`struct sock`, `task_struct`) **cannot be emitted from Rust eBPF code** today. A pre-RFC proposes `#[btf_preserve_access]`, and an experimental bpf-linker path exists (codeberg aya-core-relocations).
- **Design consequences for Lantern:**
  - (a) Prefer **tracepoints with stable formats** whose fields are flat: `tcp:tcp_retransmit_skb` (addresses and ports in the record), `sched:sched_wakeup` and `sched:sched_switch` (pids), and `skb:kfree_skb` with a drop `reason` on newer kernels (check the kernel version).
  - (b) Where you must read `struct sock` fields, generate bindings with `aya-tool` for the target kernel and pin the kernel matrix. Say "not CO-RE portable" in DESIGN.md.
  - (c) Or write those few probes in C with clang CO-RE and load them with aya userspace. That breaks the "Rust + Go only" rule, so decide explicitly.
  - CFS throttling has no clean tracepoint. Read `cpu.stat` `nr_throttled` and `throttled_usec` from cgroupfs per window instead of probing; it's simpler and robust.
- **Alternative, libbpf-rs:** Rust, 1,038 stars, v0.28.0 (2026-12-14). An idiomatic wrapper over libbpf. With libbpf-cargo, BPF programs are written in **C** (full CO-RE through clang), with a Rust skeleton. Same language trade-off as (c).
- **Sources:** https://github.com/aya-rs/aya · https://aya-rs.dev/book/ · https://archive.fosdem.org/2026/events/attachments/T7LDUJ-aya/slides/267117/aya-2026_dixkcsr.pdf · https://internals.rust-lang.org/t/pre-rfc-btf-relocations/24161 · https://codeberg.org/vad_sol/aya-core-relocations (snippet) · https://github.com/libbpf/libbpf-rs

### OpenTelemetry Collector: ocb, processor API, tail_sampling
- **ocb** builds a custom collector from a YAML list of `gomod` receivers, processors and exporters. Lantern's processor is one entry.
- **Processor API:** implement a traces processor with `processorhelper.NewTraces` (the factory pattern in `go.opentelemetry.io/collector/processor`). The API name is from memory; check it against the pinned collector version.
- **tail_sampling (contrib):**
  - beta for traces
  - buffers spans by trace ID for `decision_wait` (default **30 s**), capped at `num_traces` (default 50,000)
  - policies include `latency`, `status_code`, `ottl_condition`, `composite` and others
  - **all spans of a trace must reach the same collector**, so you need a load-balancing exporter tier
  - an optional decision cache (off by default)
- **Consequences:**
  - (1) Put the Lantern processor *after* tail_sampling in the same pipeline, so it only enriches kept (slow) traces.
  - (2) The node agent must keep at least `decision_wait` plus slack of evidence, keyed by (5-tuple, pid/tid, cgroup) and time. Size the ring buffer and memory from that and measure it.
  - (3) With a gateway tier, the processor must fetch evidence from the right node's agent (gRPC by node IP from `k8s.node.name`), or agents push evidence summaries to the gateway.
- **Sources:** https://github.com/open-telemetry/opentelemetry-collector/tree/main/cmd/builder · https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/main/processor/tailsamplingprocessor

### Kubernetes plumbing
- **kubernetes-sigs/custom-metrics-apiserver:** Go, 534 stars, v1.37.0 (2026-10-14). A library for writing your own `custom.metrics.k8s.io` adapter. Use it if Pressure serves PSI directly from the agents.
- **prometheus-adapter:** Go, 2,096 stars. It maps Prometheus queries to the custom metrics API. This is the *zero-code baseline* for PSI-driven HPA: a few lines of config on `container_pressure_cpu_waiting_seconds_total`. **Use it as the baseline to beat or match.** If the custom adapter isn't measurably better (freshness, triggers), say so.
- **scheduler-plugins (out-of-tree):**
  - `cmd/scheduler/main.go` registers plugins with `app.NewSchedulerCommand(app.WithPlugin(name, New), ...)` from `k8s.io/kubernetes/cmd/kube-scheduler/app`.
  - Deploy it as a second scheduler with a `KubeSchedulerConfiguration` profile (`schedulerName`) that enables your Score plugin. Plugin args structs must be named `<PluginName>Args`.
  - Recent plugins include `networkoverhead` (network-aware) and `peaks`, worth a look as related work.
  - Go, Apache-2.0, 1,333 stars, v0.36.8 (2026-12-18).
- **controller-runtime:** standard; not researched further.
- **Sources:** https://github.com/kubernetes-sigs/custom-metrics-apiserver · https://github.com/kubernetes-sigs/prometheus-adapter · https://github.com/kubernetes-sigs/scheduler-plugins · https://scheduler-plugins.sigs.k8s.io/docs/user-guide/develop/

### Fault injection
- **Chaos Mesh:**
  - Go, Apache-2.0, 8,021 stars, v2.8.10 (2026-12-15)
  - "Pod, network, DNS, HTTP, I/O, time, stress, kernel, block device, JVM…" faults through a privileged Chaos Daemon DaemonSet
  - Covers netem loss and delay (NetworkChaos), DNSChaos and StressChaos (CPU hog), so it gives most of the ground-truth classes.
- **Litmus:** Go, Apache-2.0, 5,761 stars. A heavier workflow framework; Chaos Mesh is simpler for this.
- **Toxiproxy:**
  - Go, MIT, 12,609 stars
  - Toxics: latency, down, bandwidth, slow_close, timeout, reset_peer, slicer, limit_data, packet_loss
  - **Caveat:** it's an L7 TCP proxy, so its "latency" does *not* cause kernel retransmits. Use it for the `app`/upstream-slow class and as a **negative control** (slow span, no kernel evidence → verdict should be `app` or upstream, not `network`).
- **Raw tc netem** (in the pod netns through `nsenter`) gives the most controlled loss and delay for the retransmit class.
- **Gaps you must script yourself:**
  - conntrack-full: lower `nf_conntrack_max` on a kind node and open many connections
  - CFS throttle: set a tiny CPU limit
  - run-queue: pin a CPU hog to the same cpuset as the target pod
- **Sources:** https://github.com/chaos-mesh/chaos-mesh · https://github.com/litmuschaos/litmus · https://github.com/Shopify/toxiproxy

### kind and PSI caveats
- A kind node is a Docker container, so **node-level PSI read inside kind comes from that container's cgroup, not the host's `/proc/pressure/cpu`**. The kind node's CPU `full` can be non-zero while the host's system-wide CPU `full` is always 0 (Kubernetes PSI blog, 2026-12-01).
- The host needs cgroup v2 (`stat -fc %T /sys/fs/cgroup` = `cgroup2fs`) and PSI enabled (`cat /proc/pressure/cpu` shows lines; add `psi=1` if the distro compiles it off).
- On macOS, the blog used Colima (`--cpu 4 --memory 8`) and ran the checks inside the VM. Grady's Mac will need Colima, Lima or OrbStack; Docker Desktop's VM kernel PSI support is UNVERIFIED.
- The blog pins nodes with `docker update --cpuset-cpus` so the control plane doesn't contend with the workload. **Copy this for reproducible PSI, run-queue and throttle faults.** Also note that Kubernetes counts all host CPUs as node capacity, so CPU% is misleading under pinning.
- The kind host kernel is shared by all "nodes". Cross-node isolation of eBPF evidence is fake in kind: every agent sees every node's kernel events unless you filter by cgroup or netns. **Filter by cgroup ID and netns in the probes**, or the confusion matrix will be contaminated. Validate on GKE or EKS for the real numbers.
- The blog's own advice: no universal PSI threshold; compare against the workload's own baseline. This argues for a per-workload baseline in Pressure's scaling rule, which is a nice design point.

---

## 20. Summary table

| Project | Lang / License | Active? | eBPF hooks | Kernel evidence joined to spans | Names root-cause layer | PSI |
|---|---|---|---|---|---|---|
| Pixie | C++ / Apache-2.0 | yes (2026-11) | eBPF (unspecified) | no | no | no |
| Hubble | Go / Apache-2.0 | yes | Cilium datapath | no (UNVERIFIED trace IDs) | flow-level verdicts | no |
| Tetragon | C+Go / Apache-2.0 | yes | kprobe/tp/uprobe via policy | no | no | no |
| Parca agent | Go / Apache-2.0 | yes | perf sampling + unwinder | profiles only | no | no |
| Coroot + node-agent | Go / Apache-2.0 (BPF GPL) | yes | kprobe/tp, delay acct (netlink) | per-app, not per-span | yes, per app (inspections); ML RCA Enterprise | no (delay acct) |
| Odigos | ? | repo 404 (UNVERIFIED) | eBPF | no | no | no |
| OBI / Beyla | Go / Apache-2.0 | yes (v1.0 2026) | eBPF L7 + stats | no (separate metrics) | no | no |
| Inspektor Gadget | C+Go / Apache-2.0 | yes | any (gadgets) | no | no | no |
| kubectl-trace | Go / MIT | dormant (2021 rel) | bpftrace | no | no | no |
| DeepFlow | Go(+Rust?) / Apache-2.0 | yes | syscall kprobe/tp, uprobe, NIC | **yes (network metrics)** | no (human traverses) | no |
| Kepler | Go / Apache-2.0 | yes | n/a (power) | no | no | no |
| Retina | Go / MIT | yes | drop reason, dns, packetparser | no | no | no |
| NetObserv agent | C+Go / Apache-2.0 | yes | TC/TCX, fentry RTT, drops, DNS | no | no | no |
| Caretta | Go / Apache-2.0 | dormant (2025-03) | eBPF | no | no | no |
| groundcover | proprietary | yes | eBPF sensor | UNVERIFIED | "Investigations" (human) | ? |
| Datadog USM/CNM | proprietary (agent Apache?) | yes | eBPF (system-probe) | flow → traces tab | not on pages read | ? |
| Koordinator | Go / Apache-2.0 | yes | cgroup, perf (CPI) | no | interference detection | **yes (collect)** |
| Trimaran | Go / Apache-2.0 | yes | n/a | no | no | no (util) |
| Crane | Go / Apache-2.0 | dormant (2024-12) | n/a | no | no | no |
| senpai / oomd | Py / C++, GPL-2.0 | dormant / yes | n/a | no | no | **yes (actuate, host)** |
| below | Rust / Apache-2.0 | yes | n/a | no | no | yes (view) |

**Lantern's defensible cell:** per-span join including scheduler evidence + automated layer verdict + published confusion matrix + PSI as actuator with an A/B result. None of the rows above fills all four. Only DeepFlow fills "joined to spans" (network only), and only Koordinator and Meta fill PSI.
