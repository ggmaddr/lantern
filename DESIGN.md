# Lantern + Pressure: design doc

- **Author:** Grady Ta. **Status:** draft from the planning session, 2026-12-20. Nothing built yet.
- **Every number here is `[X]` until a file in `bench/results/` holds it.** Numbers quoted from papers are marked as theirs.
- Reading list behind this doc: [`docs/sources.md`](docs/sources.md) (ten sources read in full), [`docs/prior-art.md`](docs/prior-art.md).

## 1. Context

- An on-call engineer is paged for a p99 latency breach. The trace shows *which* span is slow, not *why*.
  - The "why" often lives below the process: a TCP retransmit, a slow DNS lookup, a full conntrack table, threads waiting for a CPU, a CPU limit throttling the pod.
  - Today each layer has its own tool (trace UI, node dashboards, packet captures). The engineer joins them by hand, by timestamp.
  - Google's own Dapper paper lists kernel-level information as an open limitation (§7): useful for root cause, hard to tie to a trace.
- Existing tools close part of this gap (details in `docs/prior-art.md`):
  - DeepFlow attaches kernel network metrics, such as retransmits, to traces. It leaves the diagnosis to a human, and has no CPU-scheduling evidence.
  - OpenTelemetry eBPF Instrumentation (OBI) emits TCP metrics per flow, not per span.
  - GKE Network Services Monitoring gives service-level L4 metrics and per-flow logs, only in ambient-mode namespaces, with no traces.
- Separately, platform teams autoscale on CPU %. CPU % hides **waiting**: a pod can sit at low CPU while its threads queue for a core.
  - Linux PSI (pressure stall information) measures that waiting per cgroup. Kubernetes exports it (GA in v1.36) but, by design, does not act on it.
  - KEP-5394 (alpha in v1.36) turns memory and IO pressure into node taints: a yes/no filter with no CPU.

## 2. Goals

- **G1. A verdict per slow span.** For each slow span kept by tail sampling, name the most likely layer at fault (in-app compute, CPU scheduling, DNS, conntrack, TCP/network path, downstream) with the kernel evidence and a confidence. Say "unknown" when evidence is weak.
- **G2. Measured accuracy.** Score the verdict against injected faults: a confusion matrix over 7 fault kinds plus a no-fault control, n = `[X]` runs each.
- **G3. Bounded overhead.** Probes on every event, in-kernel aggregation; join and export only for slow or sampled spans. Budget in section 8.
- **G4. Pressure acts.** Per-pod PSI (with self-throttling ruled out) drives (a) contention-aware placement through a kube-scheduler Score plugin and (b) an HPA through a custom-metrics adapter.
- **G5. Runs on stock clusters.** kind, GKE and EKS from one Helm chart, cgroup v2. Portability comes from **stable tracepoints**, not full CO-RE (aya can't emit BTF relocations from Rust yet; section 4.2).

## 3. Non-goals

- **Not a tracer.** Lantern consumes spans from the OTel SDK or OBI. It does not create spans from eBPF.
- **Not a root-cause oracle.** The verdict is a hypothesis for the SRE book's "Test and Treat" step, with evidence attached.
- **Not managed-infrastructure debugging.** It runs on worker nodes. It cannot see inside a cloud load balancer, a virtual NIC or a control plane (the three-layer GKE incident is the example).
- **Not cache or memory-bandwidth interference.** PSI doesn't see it; CPI² (hardware counters) does. We show this as a negative result.
- **Not a replacement for history-based sizing** (VPA, Autopilot-style). Pressure runs next to it.
- **No multi-tenant security story** beyond least-privilege for the agent (CAP_BPF, CAP_PERFMON, read-only cgroupfs).

## 4. Architecture

### 4.1 The whiteboard (5 boxes)

```text
   ┌──────────── every node ─────────────┐
   │  Rust agent (aya eBPF)              │──▶ evidence store + PSI per pod
   └─────────────────────────────────────┘          │   (queried, not streamed)
                                                    ▼
   app spans ──▶ OTel collector: tail sampling ──▶ Lantern processor (Go) ──▶ verdict on slow spans
                                                    
   PSI per pod ──▶ Go metrics adapter ──▶ HPA    +   kube-scheduler Score plugin (Go)
```

Three sentences:
1. A small Rust agent on each node watches the kernel (TCP, DNS, conntrack, run queue) and reads each pod's pressure, keeping a short rolling window of evidence.
2. After tail sampling keeps a slow span, a Go collector processor asks that node's agent for evidence in the span's time window and names the layer at fault.
3. The same pressure signal, with self-throttling ruled out, steers placement and scaling, so the cluster acts before users feel it.

### 4.2 Node agent (Rust, aya): DaemonSet

- **Kernel side (`agent/lantern-ebpf`, Grady's core).** Candidate hooks, all to be confirmed by Grady in M2–M3:
  - TCP retransmits: tracepoint `tcp:tcp_retransmit_skb`.
  - Connection lifecycle and handshake time: tracepoint `sock:inet_sock_set_state`.
  - DNS latency: UDP/TCP port 53 send and receive per socket (kprobes or a socket filter; choice is Grady's).
  - Conntrack drops: `skb:kfree_skb` with its drop reason, or a kprobe on conntrack insert failure.
  - Run-queue wait: `sched:sched_wakeup`, `sched:sched_wakeup_new`, `sched:sched_switch` (wakeup-to-run time per thread).
  - Prefer tracepoints and BTF-enabled raw tracepoints over kprobes: they are stable across kernel versions.
  - 🟥 **CO-RE limit:** the Aya FOSDEM 2026 slides say Rust can't yet produce BTF relocations. So Rust probes can't portably read kernel struct fields (`struct sock`, `task_struct`). Rule: use only tracepoints whose records hold the fields we need. If a hook needs a struct field, either pin generated bindings to the tested kernels (and say it isn't portable) or write that one probe in C with libbpf (Grady's call; it breaks the two-language rule, so record why).
  - kind caveat: all kind nodes share one kernel, so every event is filtered by cgroup id and network namespace before matching.
- **Read from cgroupfs, not eBPF:** `cpu.pressure`, `memory.pressure`, `io.pressure`, and `cpu.stat` (`nr_throttled`, `throttled_usec`) per pod cgroup.
- **In-kernel aggregation:** per-connection and per-cgroup counters in BPF maps where possible; ring buffer only for discrete events (retransmit, drop, DNS answer). Keeps user-space wakeups bounded.
- **User side (`agent/lantern-agent`):**
  - loader, ring-buffer reader, map pollers (agent-written plumbing);
  - cgroup id → pod metadata cache (agent-written);
  - **matching** of events to (pod, connection 5-tuple, thread) keys (`matching.rs`, Grady's core);
  - **evidence store:** per-pod, time-bucketed, bounded ring of `[X]` s (must outlive the tail-sampling decision wait); oldest buckets dropped first; memory capped at `[X]` MiB;
  - **query API:** `GET /evidence?pod_uid=&peer=&from=&to=` → JSON (section 6);
  - **Prometheus endpoint:** per-pod PSI ratios and throttling, plus the agent's own overhead counters;
  - **PSI signal** (`psi.rs`, Grady's core): window, per-workload baseline, throttle rule.

### 4.3 Lantern collector processor (Go)

- Custom OTel collector built with the OpenTelemetry Collector Builder (OCB).
- Pipeline: `otlp receiver → k8sattributes → tail_sampling (latency + probabilistic policies) → lanternprocessor → exporter`.
- Tail sampling holds a trace for its `decision_wait` (30 s by default), so each agent keeps at least that much evidence plus margin.
- Topology: a **gateway** collector (Deployment) behind a trace-id load-balancing exporter, so all spans of a trace meet in one place. The processor finds the node from `k8s.node.name` and queries that node's agent over HTTP.
- Why query, not stream: only slow spans cost a network call. Streaming all evidence to the gateway would make cost follow kernel event rate, not slow-span rate (the Dapper argument).
- Output: span attributes `lantern.verdict`, `lantern.confidence`, `lantern.evidence.*` (names fixed in section 6), plus a span event per evidence item.
- **Verdict rules** (`collector/processor/lanternprocessor/verdict/`): Grady's core.

### 4.4 Pressure (Go)

- **Metrics adapter:** built on `kubernetes-sigs/custom-metrics-apiserver`; serves `pods/lantern_pressure` from the agents' Prometheus endpoints. Signal logic in `adapter/pkg/signal/` is Grady's core.
- **HPA:** standard `autoscaling/v2` on the custom pod metric. No fork of the HPA controller.
- **Scheduler Score plugin:** out-of-tree, built with `kubernetes-sigs/scheduler-plugins` framework, run as a **second scheduler** (`schedulerName: lantern-scheduler`) so the default scheduler is untouched. Scores nodes by node CPU PSI and the latency-critical pods already there. `score.go` is Grady's core.
- **Baseline arms** for every Pressure result: CPU-% HPA, kubelet-exported PSI (cAdvisor `container_pressure_cpu_waiting_seconds_total`) instead of the agent's.

### 4.5 Harness (agent-written)

- Test app: a 3-service chain (gateway → api → store) instrumented with the OTel Go SDK, plus a DNS lookup on a configurable path.
- Load: open-loop generator with a fixed arrival schedule and HdrHistogram output (no coordinated omission).
- Faults (`harness/faults/`), each switchable with start/stop timestamps logged:
  1. `loss`: packet loss on one pod's interface (`tc netem loss`);
  2. `delay`: added network delay (`tc netem delay`); not Toxiproxy, whose user-space delay makes no kernel signal (used only as an extra "app looks slow" control);
  3. `dns`: slow DNS (CoreDNS plugin delay or a slow upstream);
  4. `conntrack`: conntrack table nearly full (lower `nf_conntrack_max`, fill with idle flows);
  5. `throttle`: tight CPU limit on the victim pod (self-throttling);
  6. `neighbour`: CPU-hungry pod on the same node (run-queue contention);
  7. `compute`: in-app CPU work with no kernel signal (the SRE book's App Engine case);
  - control: no fault;
  - extra for M5: two faults at once; an L3-cache-thrashing neighbour.

## 5. Why Rust + Go, and not C++

| Part | Language | Why |
|---|---|---|
| eBPF programs + node agent | **Rust (aya)** | Runs on every node: no garbage-collector pauses, memory safety in a privileged process, kernel and user side in one language with shared structs. aya needs no libbpf or clang at runtime. It loads BTF and applies relocations, but Rust can't yet *emit* BTF relocations, so we lean on tracepoints (section 4.2). |
| Collector processor, metrics adapter, scheduler plugin | **Go** | The OTel collector, client-go, custom-metrics-apiserver and kube-scheduler are Go. A scheduler plugin is compiled into the scheduler binary, so it **has** to be Go. |
| C++ | not used | No foothold in Kubernetes tooling. A C++ agent buys speed Rust already gives, with memory-safety risk in a root-level process on every node. libbpf (C) is the alternative to aya; rejected in section 10. |

## 6. Interfaces (the contract between workstreams)

Change these here first, then in code.

- **Evidence query request** (processor → agent): `GET /evidence?pod_uid=&peer=&from=&to=`.
  - `from`, `to`: wall-clock Unix time in nanoseconds (span window plus padding).
  - `peer`: optional, `host:port` or `host`, from the span's `network.peer.*`, `server.*` or `net.peer.*` attributes.
- **Evidence query response** (agent → processor), JSON, one object per evidence kind:
  - `pod_uid`, `node`, `window_start_ns`, `window_end_ns`
  - `tcp`: `retransmits`, `rto_events`, `syn_retries`, `srtt_us_max`, `peers` (list of `{peer, retransmits, rto_events, syn_retries, srtt_us_max}`)
  - `dns`: list of `{qname_hash, latency_us, rcode}`; `qname_hash` is a hex string
  - `conntrack`: `drops`, `insert_failed`
  - `cpu`: `runq_wait_us_total`, `runq_wait_us_p99`, `throttled_us`, `nr_throttled`
  - `psi`: `cpu_some_avg10`, `cpu_full_avg10`, `memory_some_avg10`, `io_some_avg10`
  - `coverage`: list of kind names (`tcp`, `dns`, `conntrack`, `cpu`, `psi`) whose probes were live in the window (so "no evidence" and "probe down" differ)
  - `lossy`: true if the ring buffer dropped events in the window
  - a missing kind object means the agent sent none
- **Span attributes** (processor output): `lantern.verdict` (one of `in_app`, `cpu_sched`, `cpu_throttle`, `dns`, `conntrack`, `network`, `downstream`, `unknown`), `lantern.confidence` (0–1), `lantern.evidence.<kind>.<field>`, `lantern.agent_query_ms`.
  - Added by WS-E: `lantern.runner_up` (a verdict value, section 7), `lantern.drivers` (list of `<kind>.<field>` that drove the verdict), `lantern.agent_outcome` (`ok`, `timeout`, `error`, `bad_status`, `bad_body`, `no_endpoint`), `lantern.evidence.coverage` (list), `lantern.evidence.lossy` (bool).
  - The `dns` list becomes `lantern.evidence.dns.answers` and `lantern.evidence.dns.latency_us_max`; each list item is also a span event (`lantern.evidence.dns`, `lantern.evidence.tcp.peer`).
- **Agent Prometheus metrics** (agent → metrics adapter and scheduler plugin), on `/metrics` of pods labelled `app.kubernetes.io/name=lantern,app.kubernetes.io/component=agent`. Added by WS-E:
  - per pod, labels `namespace`, `pod`, `pod_uid`: `lantern_pod_cpu_pressure_some_avg10`, `lantern_pod_cpu_pressure_full_avg10` (gauges, percent 0–100), `lantern_pod_cpu_throttled_usec_total`, `lantern_pod_cpu_nr_throttled_total` (counters);
  - per node, label `node`: `lantern_node_cpu_pressure_some_avg10` (gauge, percent 0–100).
- **Result files** (`bench/results/<date>-<commit>/`): one JSON per run with `hardware`, `kernel`, `cpu_pinning`, `n`, `command`, `commit`, and the metrics. WS-F owns the schema.

## 7. Attribution model

- **Inputs per slow span:** duration, start/end time, pod, peer address, child spans (from the trace), and the evidence response for that window.
- **Output:** one verdict, a confidence, the evidence that drove it, and the runner-up.
- **Shape of the rules (Grady writes them):**
  - Downstream first: if a child span covers most of the duration, blame downstream and recurse there.
  - Then kernel evidence ranked by **time explained**: run-queue wait of the span's threads, throttled time, DNS latency, retransmit timeouts, SYN retries. Each converts to an estimate of time added to this span.
  - If no kernel evidence explains a meaningful share, say `in_app` (the App Engine case).
  - If two kinds explain similar time, report both and lower the confidence.
- 🟧 **Honest limits of the model:**
  - **Shared connections:** one retransmit on an HTTP/2 or gRPC connection delays every stream on it. The evidence is per connection, so every span on it gets the same evidence (Dapper §7's coalescing problem).
  - **Thread attribution:** run-queue wait is per thread. In thread-pool runtimes (Go, async Rust, Java) the thread serving a request changes; v1 uses all threads of the pod in the window, which over-counts.
  - **"Layer times add up to the span"** (sheet A-02) is an estimate, not a decomposition. The page labels the unexplained remainder as such.
  - **Correlation, not causation.** Evidence in the window is not proof it caused the delay; the confusion matrix measures how often the guess is right.

## 8. Overhead budget (targets, all `[X]` until measured)

| What | Budget | How measured (M5) |
|---|---|---|
| Agent CPU per node | ≤ `[X]`% of one core at `[X]` req/s | `cpu.stat` of the agent's cgroup, plus `bpftool prog show` run time with `kernel.bpf_stats_enabled=1` |
| Added p99 latency to the app | ≤ `[X]` µs | open-loop load, agent off vs probes on vs full pipeline, n = `[X]` |
| Agent memory | ≤ `[X]` MiB | RSS + BPF map sizes |
| Evidence store window | `[X]` s (≥ tail-sampling decision wait) | config |
| Query cost per slow span | ≤ `[X]` ms, `[X]` bytes | processor histogram `lantern.agent_query_ms` |
| Ring-buffer drops | `[X]` per minute at `[X]` events/s | agent counter |

- **What scales with what:** probe cost follows kernel event rate (every packet, every context switch). Join and export cost follow the slow-span rate. The sched tracepoints are the most expensive; there is a config switch to turn them off and the overhead table shows both.

## 9. Failure modes

| Failure | Effect | Handling |
|---|---|---|
| Agent down or restarting on a node | No evidence for spans on that node | Processor marks `lantern.verdict=unknown`, `coverage` empty; never blocks the pipeline. Query timeout `[X]` ms. |
| Probe fails to load (kernel without BTF, missing tracepoint) | One evidence kind missing | Agent starts with the rest and reports `coverage`; verdict can't blame a layer it couldn't see. |
| Ring buffer full | Lost events | Counted and exported; evidence carries a `lossy` flag. |
| Evidence evicted before the query | Late tail-sampling decision | Window sized above decision wait; count misses. |
| Clock skew between span time and kernel time | Wrong window | Agent converts `bpf_ktime_get_ns` (monotonic) to wall clock at load time and re-syncs every `[X]` s; window padded by `[X]` ms. |
| Pressure metric missing | HPA has no data | HPA keeps its current replica count (standard HPA behaviour); alert. |
| Second scheduler down | Pods with `schedulerName: lantern-scheduler` stay Pending | Only opted-in pods use it; documented; runbook says switch back to default. |
| Self-throttling read as contention | Scale-out that doesn't help | Throttle rule in the PSI signal; tested scenario in M6. |
| Flapping | Replicas up and down | HPA stabilisation window + signal hysteresis; flaps counted in every run. |

## 10. Alternatives considered and set aside

- **Use DeepFlow and add rules on top.** Closest prior art. Set aside because the point is to own and measure the join and the verdict, and to add CPU-scheduling evidence; DeepFlow's server-side stack is large. Credit it, compare on the same faults if time allows.
- **Use OBI (ex-Beyla) to make spans.** Kept as an option for apps without an SDK; Lantern consumes OBI spans the same as SDK spans. Not a substitute: OBI's TCP metrics are per flow, not on spans.
- **libbpf-rs or C with libbpf instead of aya.** libbpf (C programs, Rust user side via libbpf-rs) has full CO-RE today. aya chosen for one language on both sides and no C toolchain at build time. Cost of that choice: no BTF relocations from Rust yet, so tracepoint-only probes; aya's API also still changes between releases. Fallback for one probe: C + libbpf, decided per probe and written down.
- **Stream all kernel events to the collector.** Rejected: cost follows kernel event rate.
- **Attach evidence in the app via the SDK (Dapper's own tentative idea: snapshot kernel parameters from user level).** Rejected: needs code changes in every app and can't see run-queue wait from inside.
- **Fork the HPA controller or write a custom autoscaler.** Rejected: a custom metric on the stock HPA is what a platform team would accept.
- **Taints (like KEP-5394) instead of a score.** A taint is yes/no and blocks all pods; a score ranks nodes for latency-critical pods only. We compare against a taint-style filter in M7 if time allows.
- **Cap the antagonist (CPI²'s action) instead of scaling or moving the victim.** Strong option; a stretch goal ("cap" arm) because it needs the neighbour-correlation step CPI² describes.
- **sidecar or node proxy (ambient) telemetry.** Proxies see L4/L7, not the kernel's run queue or conntrack.

## 11. Evaluation plan (every number `[X]`)

All runs: open-loop load at `[X]` req/s, HdrHistogram, hardware + kernel + pinning + n printed beside each number, results in `bench/results/<date>-<commit>/`, one command per experiment.

| # | Experiment | Setup | Metric | Baseline | Result |
|---|---|---|---|---|---|
| E1 | Attribution accuracy | 7 faults + no-fault control, `[X]` runs each, random order | confusion matrix (fault injected × verdict), per-class precision and recall | majority-class guess; simple rule ("retransmits > 0 → network"); per-service time-series correlation (Coroot style) | `[X]` |
| E1b | Per-request vs per-service | same service, two pods, only one on a contended node | % slow spans named correctly per pod | per-service correlation | `[X]` |
| E2 | Two faults at once | pairs: loss+neighbour, dns+throttle, `[X]` runs | which verdict, runner-up | none (descriptive) | `[X]` |
| E3 | No kernel signal | `compute` fault | % runs named `in_app` | none | `[X]` |
| E4 | False alarms | no-fault control, natural tail | % slow spans given a non-`in_app`, non-`unknown` verdict | none | `[X]` |
| E5 | Overhead | agent off / probes only / sched probes off / full | p50/p99/p99.9 latency, agent CPU, memory, ring drops | agent off | `[X]` |
| E6 | Portability | kind (Ubuntu 24.04 kernel), GKE node image, EKS node image | probes loaded, smoke test pass, kernel versions | none | `[X]` |
| E7 | Pressure, four arms | noisy neighbour on bench box, `[X]` runs per arm | p99, SLO-violation minutes, replica-minutes, flaps | CPU-% HPA; Trimaran (utilisation score) | `[X]` |
| E8 | Self-throttling | `throttle` fault | replicas added (want 0) | naive PSI HPA | `[X]` |
| E9 | Signal speed | step change in contention | time from contention to metric change: agent PSI vs kubelet PSI | kubelet path | `[X]` |
| E10 | Honest negative: L3 thrash | cache-thrashing neighbour | PSI change vs victim p99 change | none | `[X]` |
| E11 | Time to root cause (small, qualitative) | seeded incidents, with trace UI + dashboards vs with Lantern verdicts | minutes to correct layer, n = `[X]` people | dashboards | `[X]` |

- 🟧 E11 has tiny n and is labelled qualitative on the page.
- 🟧 Accuracy on injected faults is not accuracy in production. The page says so.

## 12. Open questions for Grady

- Which DNS hook: kprobes on UDP send/receive, or a socket filter? (Trade-off: per-socket pairing vs packet parsing.)
- Thread attribution for runtimes with thread pools: accept over-counting in v1, or tag request threads via OTel `thread.id`?
- Tail-sampling latency threshold: fixed (`[X]` ms) or per-route p99?
- Is the "cap the antagonist" arm in scope for week 6 or a stretch?
- 🟥 If a needed hook has no tracepoint with the fields: pinned bindings (not portable) or one C/libbpf probe? Decide in M3.
