# Source review for Lantern + Pressure

Read 2026-12-20 by the planning session (five reader agents, each told to read the full text). Every number below is **the source's own number**, quoted with its section. None of it is a Lantern result.

## Verdict in one table

| # | Source | Read in full? | Our old "what we add" | Verdict | New one-liner (now in `../PROJECT-IDEAS.md` 3.2) |
|---|---|---|---|---|---|
| 1 | Three-layer GKE mystery (Thakur, 2026-10-30) | Yes | Per-request evidence from every layer, with a verdict | 🟧 Reword | All root causes were inside Google-managed infra. Lantern on worker nodes would rule out the app, node CPU and conntrack fast and point at "the path past this node". It would **not** find the managed-infra bugs. |
| 2 | Network Services Monitoring (Colley, 2026-12-01, Preview) | Yes | Joined to one request's trace, not only fleet graphs | 🟩 Holds, reworded | It already goes to service-level L4 metrics and per-flow VPC Flow Logs, but only in ambient namespaces, with no traces and nothing below the socket. Lantern adds node-kernel evidence on one request's span, no mesh needed. |
| 3 | Ambient networking for GKE (Crall, 2026-11-20, GA) | Yes | No sidecar means no sidecar spans, so visibility moves to the kernel | 🟧 Reword | The post never talks about tracing. Visibility moves to a shared **per-node proxy**, not the kernel. "Fewer per-pod spans" is our inference; say so. |
| 4 | Using PSI to diagnose contention (Ware, 2026-12-01) | Yes | PSI as a trigger for scaling and placement | 🟩 Holds | Manual diagnosis only. Its own example: high PSI from the pod's **own CPU limit** (throttling), so the trigger must rule out self-throttling, and the author warns against one fixed threshold. |
| 5 | The shift to cgroup v2 (Xu, 2026-10-06) | Yes | PSI per pod available everywhere | 🟧 Reword | v1.35 kubelet refuses cgroup v1 by default (override exists; removal planned v1.38). PSI also needs kernel 4.20+, `CONFIG_PSI=y`, no `psi=0`. `KubeletPSI` is GA in v1.36, so **the kubelet already exports PSI**: we must say why the agent reads it itself. |
| 6 | Dapper (Sigelman et al., 2010) | Yes | Kernel context only on sampled or slow traces, cost bounded | 🟧 Half holds | Dapper §7 itself lists kernel-level information as an open limitation (great hook). But Dapper never samples by latency (that is OTel tail sampling), and probes fire on every event, so only join/export cost follows the sample rate; probe cost is measured separately. |
| 7 | CPI² (Zhang et al., EuroSys 2013) | Yes | Same antagonist question on Kubernetes with PSI | 🟥 Wrong as written | CPI (hardware counters) catches cache/memory-bandwidth interference that PSI does **not** see. PSI catches run-queue, memory and IO stalls. Complementary, not a stand-in. CPI² **caps the antagonist** and argues scaling the victim is wasteful (§1); it lists scheduler feedback as future work (§9). |
| 8 | Autopilot (Rzadca et al., EuroSys 2020) | Yes | History-based; Pressure reacts within seconds | 🟧 Half holds | Vertical is history-based (12 h / 48 h half-lives). Horizontal scales **up immediately** on CPU or a custom signal (e.g. p95 latency) and down over days. §7 leaves noisy neighbours to Borg/CPI². Our "seconds" stays `[X]`. |
| 9 | Borg (Verma et al., EuroSys 2015) | Yes | Sharing is exactly where noisy neighbours come from | 🟧 Overstated | Borg measured sharing costs about 3% mean CPI (§5.2) and handles interference itself (§6.2: cgroups, latency-sensitive class, tuned scheduler). Residual interference remains; Lantern targets the per-request cases. Fig. 13 already measures run-queue wait: cite it. |
| 10 | SRE book ch. 12, Effective Troubleshooting | Yes | Speeds up examine and diagnose | 🟩 Small fix | The steps are Problem report → Triage → Examine → Diagnose → **Test and Treat** → Cure. Lantern's verdict is a hypothesis for Test and Treat, because spurious correlation is the chapter's main pitfall. Its App Engine case (in-app CPU, no RPC) becomes a fault-injection case: Lantern must say "in-app compute". |

## What this changes in the plan

- **The trigger must rule out self-throttling.** High CPU PSI with CFS throttling on the same pod means "raise the limit", not "add replicas" (source 4). Pressure reads `cpu.stat` throttling next to PSI.
- **Scale the victim, or move it, or cap the antagonist?** CPI² argues scaling the victim wastes money. Pressure's main act becomes **placement** (scheduler score) plus HPA only when the whole service is pressured; the experiment compares both.
- **Don't claim CPI-style antagonist detection.** Say "detects pressure". If we add a neighbour-correlation step (victim PSI vs neighbour CPU), it is a stretch goal, credited to CPI².
- **Why the agent reads PSI itself:** the kubelet exports it (GA v1.36), but only at scrape interval through cAdvisor. The agent reads `cpu.pressure` at a finer interval `[X]` s and joins it with Lantern's run-queue data. We measure both paths and keep the kubelet path as the baseline.
- **Kernel evidence is a hypothesis, not a proof.** The verdict carries its evidence and a confidence, and the "no kernel evidence" case names in-app compute.
- **Hook for interviews:** Dapper §7 lists kernel-level information as an open problem. Lantern is one answer on open-source stacks.

## Newer work that shrinks the gap (details in `prior-art.md`)

- **DeepFlow (SIGCOMM 2023)** already attaches kernel network metrics such as TCP retransmits to traces on Kubernetes. What it lacks: an automatic per-span verdict, CPU run-queue and throttling evidence, a scored accuracy test.
- **OpenTelemetry eBPF Instrumentation (OBI, ex-Beyla) v1.0** emits TCP RTT and retransmit metrics, but as flow metrics, not on spans.
- **KEP-5394 PSI node conditions** (alpha v1.36, gate `PSINodeCondition`) turn memory and IO pressure into NoSchedule taints: a binary filter, no CPU, no score.
- **Red Hat descheduler work (Dec 2024)** evicts pods and taints nodes on node CPU PSI; it chose not to write a scheduler plugin.
- **Not yet read, check before claiming novelty:** NRCAC (INFOCOM 2025), MicroLens (IBM, KubeCon NA 2025), Koordinator's PSI use (koordetector).

---

# Full notes per source


All five URLs resolved as given (no redirects). All five full bodies read. The two kubernetes.io pages are long (sidebar/index first), so they were read in two parts and the full post body was found in the second part.

## 1. When the Kubernetes API went silent: a three-layer networking mystery
- Author: Akash Thakur (Sr. Technical Solutions Engineer, Google Cloud). Date: 2026-10-30.
- URL read: https://cloud.google.com/blog/products/networking/the-three-layer-gke-network-mystery
- Full body read: yes.

What it says:
- Customer case from Jan 2026, multi-cluster GKE in europe-west. Pods, system pods, DaemonSets and even laptops and GitHub runners got intermittent `i/o timeout` to the API server VIP (reached through Private Service Connect). About 800 developers were blocked, and it was escalated to P0.
- Suspects ruled out: a custom kopf operator, External Secrets and security agents, conntrack exhaustion (table about 50% of a 1.3M max) and control-plane overload (scaling the control-plane VM did not help).
- Diagnosis: simultaneous packet captures at the host NIC, Google's virtual NIC and inside the kube-apiserver container. Clients sent SYNs and got stray ACKs back instead of SYN-ACKs. Wireshark flagged "TCP port numbers reused".
- Path: pod, then PSC NAT, then internal passthrough NLB, then control-plane VM, then Envoy, then kube-apiserver. PSC NAT makes 5-tuple reuse common.
- Clue: a user-space packet switch counter for invalid ACK drops spiked after a rollout. That rollout began dropping RFC 5961 challenge ACKs, which normally make the client RST and clear stale state.
- The root cause was three bugs together: (1) packet reordering on the virtual NIC's slow first-packet path delayed the client FIN; (2) Envoy half-closed with `shutdown(SHUT_WR)`, so the socket was never orphaned and `tcp_fin_timeout` never fired, leaving it stuck in FIN_WAIT_2; (3) a Linux bug (6.1 and 6.6 COS kernels) where `tcp_ack()` returned 0 on an old but acceptable ACK and the FIN was dropped. The post names upstream fix commit 795a7dfbc3d9 ("accept old ack during closing"), says it is fixed in 6.9.7 with backports, and says it shipped in GKE 1.33.5+ COS images.
- Fixes: rollback of the packet switch change (Feb), a proper PSC challenge-ACK fix with a PacketDrill test, and the kernel patch. About two weeks of joint debugging across 7 or 8 teams. Recovered by early March.
- Lessons: one symptom can have causes at several layers, and you need captures at several points at the same time.

What it leaves open:
- No proposal for always-on tooling. The fix was manual pcaps and netstat. It does not connect the timeouts to app traces.
- Every root cause was on Google-managed infrastructure (PSC, the virtual NIC, the control-plane VM kernel and Envoy), not on customer worker nodes.

Claim 1 ("per-request evidence from every layer in one view, with a verdict"): needs rewording.
- Lantern runs on worker nodes. It would see the client side: SYN retransmits and connect timeouts to the API VIP, with no conntrack drops and low run-queue wait. That is enough to say "the network beyond this node, not the app or the node". It could not have seen the FIN_WAIT_2 socket, the dropped challenge ACK or the kernel bug, because those were on hosts the customer cannot instrument. Also, most traffic here was API-server client calls, not traced user requests.
- Suggested one-liner: "The post shows a weeks-long manual hunt across layers. Lantern would rule out the app, the node's CPU and conntrack in seconds and point at the network path past the node, by attaching retransmit and handshake-timeout evidence to each failing call. It would not find root causes inside managed infrastructure."

## 2. Network Services Monitoring for GKE
- Actual title: "Bridge app-to-network diagnostics with Network Services Monitoring". Author: Mary Colley (Product Manager). Date: 2026-12-01. Status: Preview.
- URL read: https://cloud.google.com/blog/products/networking/network-services-monitoring-gke-network-diagnostics
- Full body read: yes.

What it says:
- Goal: stop the back-and-forth between app owners and network admins when a GKE service times out or drops connections.
- It works only with GKE ambient networking. You label the namespace `networking.gke.io/dataplane-mode=ambient` and `networking.gke.io/ambient-network-metrics=enabled`, then enable `telemetry.googleapis.com` and `monitoring.googleapis.com`.
- It gives L4 metrics "generated from the data plane", with no agents, SDKs or code changes, aligned to OpenTelemetry semantic conventions. Metrics include throughput (`proxy.network.io`), open connections (`proxy.network.connection.count`), resets, timeouts and TLS failures.
- It shows a one-hop service dependency map with traffic and error overlays and top talkers, plus predefined alerts. App Hub supplies the application and service context.
- Drill-down: one click opens VPC Flow Logs (needs Flow Analyzer) filtered to the service and time window, with the 5-tuple, cluster, namespace, pod and node. From there you can run Connectivity Tests (firewall, network policy, routes).
- There is a link to the app-monitoring dashboard for app-side debugging.

What it leaves open:
- It does not mention eBPF or name the data-plane mechanism. It has no distributed tracing or span integration.
- It has no per-request view. The detail levels are service-level L4 metrics and then sampled per-flow VPC Flow Logs.
- It has nothing below the socket on the node: no retransmit causes, DNS latency, conntrack drops or CPU run-queue wait.
- It only covers ambient-enabled namespaces. It gives no GKE version, GA date or pricing.

Claim 2 ("joined to the trace of one request, not only fleet-level graphs"): holds, with a fix to the wording.
- It is wrong to call the post "fleet-level only". It already goes down to service-level dependency maps and per-flow records (5-tuple plus pod and node), and it already links app and network views.
- Suggested one-liner: "Network Services Monitoring correlates at the service and flow level (L4 metrics, then VPC Flow Logs), but it is ambient-only and has no traces. Lantern attaches node-kernel evidence (retransmits, DNS delay, conntrack drops, run-queue wait) to the OTel trace of one slow request, without needing a mesh."

## 3. Ambient (sidecarless) networking for GKE
- Actual title: "Introducing ambient networking for GKE" (the HTML title is "Ambient networking for GKE: sidecarless service mesh"). Author: Chris Crall (Product Manager). Date: 2026-11-20. Status: GA announcement.
- URL read: https://cloud.google.com/blog/products/networking/ambient-networking-for-gke-sidecarless-service-mesh
- Full body read: yes.

What it says:
- It moves mesh functions out of per-pod sidecars into shared per-node parts plus a managed control plane.
- Control plane: Traffic Director (xDS), Certificate Authority Service for workload identity and mTLS certs, the GKE control plane, and a Gateway controller that reads Gateway CRDs.
- Node parts (namespace `gke-managed-ambient`): an NRI plugin that redirects pod traffic, an xDS "ambient agent", and a shared per-node L4 Envoy "node proxy". The node proxy handles mTLS, authz policy and load balancing, and emits telemetry.
- Features: automatic mTLS, authorization policies, and "L4 and L7 metrics out of the box". It ties into Network Services Monitoring (launched the same day).
- Claimed benefits: proxy upgrades without restarting app pods, and up to 10x less resource use than sidecars for L4 mesh features.

What it leaves open:
- It never mentions ztunnel or waypoint proxies. This is Google's own design (a node Envoy plus Traffic Director), not upstream Istio ambient wording.
- It does not explain where L7 handling or the L7 metrics come from.
- It says nothing about distributed tracing or what happens to sidecar spans. It gives no GKE version requirements.

Claim 3 ("no sidecar means no sidecar spans, so network visibility moves to the node kernel"): needs rewording. The causal claim goes beyond the post.
- The post does say visibility moves to a per-node component, but that component is the node L4 Envoy proxy, which emits metrics (and it advertises L7 metrics). It does not say spans are lost, and it does not say "kernel".
- Do not claim ztunnel or waypoints from this post.
- Suggested one-liner: "Ambient GKE replaces per-pod sidecars with a shared per-node L4 Envoy that emits L4/L7 metrics. The post says nothing about per-request tracing. Lantern goes below that proxy, into the node kernel, and adds per-request evidence to app spans whether or not a mesh is installed."
- Flag as an inference, not from the post: "sidecar spans disappear" applies only to meshes that used to make client and server proxy spans. Check the GKE ambient docs before saying it.

## 4. Beyond CPU Utilization: Using PSI to Diagnose Kubernetes Resource Contention
- Author: Nitin Ware. Date: 2026-12-01 (page last modified 2026-11-26).
- URL read: https://kubernetes.io/blog/2026/12/01/using-psi-to-diagnose-kubernetes-resource-contention/
- Full body read: yes (second half of the page).

What it says:
- CPU utilization does not show waiting. PSI does: CPU `some` is the share of time at least one runnable task waited for CPU, averaged over avg10, avg60 and avg300. The author uses `some avg10` and ignores `full`.
- PSI metrics are stable (GA) as of Kubernetes v1.36. Access is through the kubelet Summary API (`/api/v1/nodes/<node>/proxy/stats/summary`, which has `.node.cpu.psi` and `.pods[].cpu.psi`) and through `/metrics/cadvisor`, which has per-container `container_pressure_cpu_waiting_seconds_total`.
- Experiment: a kind cluster with the worker pinned to 2 CPUs, busy-loop pods, kind v0.33.0, k8s v1.36.1, metrics-server v0.8.0.
  - A: 1 pod, fully busy, pressure about 0.3%.
  - B: 3 pods, same node CPU, pressure about 99.6%. `kubectl top` looked similar to A, and pod-level PSI showed the contention.
  - C: a pod with a 500m limit on a mostly idle node had pressure about 75%. This was caused by CFS throttling (`container_cpu_cfs_throttled_periods_total` = 1905), not by noisy neighbours.
- How to read it: high usage and low pressure is fine. High usage and high pressure means contention, so look at neighbours, requests and placement. Pressure with spare node CPU points to the pod's own limit, so check throttling.
- It warns against one fixed PSI threshold. Compare to each workload's baseline and confirm pressure moves with latency or queue depth, using app metrics and traces.
- Appendix: needs a cgroup v2 host with PSI enabled. Inside kind, node PSI comes from the kind container's cgroup.

What it leaves open:
- It covers CPU PSI only, not memory or IO.
- It does not mention HPA, KEDA, custom or external metrics, scheduler scoring, eviction, alert rules or any automation. Everything in it is manual diagnosis.
- It gives no kernel version and no feature-gate history.

Claim 4 ("PSI as a trigger for scaling and placement"): holds. The post does not suggest autoscaling or placement on PSI. Its interpretation table does point at "placement" as the place to look, so placement is a natural next step, not something new to the post.
- Two cautions from the post itself that the design must handle:
  - (a) Pressure can come from the pod's own CPU limit (run C). Scaling out on that pressure is the wrong move; the fix is the limit. So the scaling logic has to subtract or gate on throttling.
  - (b) The author advises against a single threshold, so the trigger needs a per-workload baseline.
- Suggested one-liner: "The PSI post uses pod PSI to diagnose contention by hand and warns against fixed thresholds. Pressure turns it into an automatic trigger: it scales on per-workload PSI only when pressure is not explained by CFS throttling, and scores nodes for placement."

## 5. The Shift to cgroup v2 in Kubernetes: What You Need to Know
- Author: Paco Xu (DaoCloud). Date: 2026-10-06 (last modified 2026-12-02).
- URL read: https://kubernetes.io/blog/2026/10/06/kubernetes-cgroups-v2-shift/
- Full body read: yes (second half of the page).

What it says:
- cgroup v2 support has been stable since v1.25, and v1 has been in maintenance mode since v1.31. In v1.35 the kubelet setting `failCgroupV1` defaults to true, so the kubelet will not start on v1 nodes unless you set `failCgroupV1: false`. v1 is still a fallback in 1.36 and is scheduled for removal in v1.38 (KEP-5573). kubeadm preflight errors on v1 with kubelet 1.35+.
- Requirements: kernel 5.8+ minimum (5.9+ with Memory QoS); containerd 1.4+ (2.0+ for driver auto-detect) or CRI-O 1.20+; matching cgroup drivers, with systemd recommended. Driver auto-detect (KEP-4033) is stable in v1.34.
- PSI: covers CPU, memory and IO at node, pod and container level. It needs cgroup v2, Linux 4.20+, `CONFIG_PSI=y` and no `psi=0` boot flag. `KubeletPSI` is stable and locked on, so the kubelet exposes PSI by default through the Summary API and `/metrics/cadvisor`.
- Memory QoS (`memory.high`, plus `memory.min` and `memory.low` with `memoryReservationPolicy: TieredReservation`) is still alpha in v1.36.
- `singleProcessOOMKill` defaults to false on v2 (`memory.oom.group`). The v2 device controller uses cgroup BPF (Cilium uses `/run/cilium/cgroupv2`). In-place pod resize is GA in 1.35. A non-linear `cpu.shares` to `cpu.weight` conversion ships in crun 1.23 and runc 1.3.2.
- A debugging walk-through goes from the pod spec through CRI, OCI, systemd and the cgroupfs files (`cpu.max`, `cpu.weight`, `memory.max`).

What it leaves open:
- It does not say which managed providers or distros default to v2, or what they do about `psi=0` or CONFIG_PSI.
- It does not discuss PSI overhead or using PSI for automation.

Claim 5 ("per-pod PSI available everywhere since cgroup v2 is default"): needs rewording. "Everywhere" is too strong.
- Conditions: cgroup v2, kernel 4.20+ with CONFIG_PSI and no psi=0, and Kubernetes 1.36+ for GA (beta in 1.34 by title; not read in full). v1 nodes still run with the override until the planned v1.38 removal.
- Suggested one-liner: "From Kubernetes 1.35 the kubelet refuses cgroup v1 by default, and from 1.36 KubeletPSI is GA and always on. So any 1.36+ node with a PSI-enabled kernel exposes per-pod CPU, memory and IO PSI through the kubelet, with no extra agent."
- Design note: since the kubelet already exposes pod PSI, say why Pressure reads it from the eBPF agent or cgroupfs instead of `/metrics/cadvisor`. For example: a faster refresh than the scrape interval, or joining it with the Lantern data. Otherwise a reviewer will ask why not use the kubelet.

## Cross-cutting
- Mentioned only by title, not read: "Kubernetes v1.34: PSI Metrics for Kubernetes Graduates to Beta" (2025-09-04) and "Kubernetes v1.36: PSI Metrics for Kubernetes Graduates to GA" (2026-05-12). Mark them UNVERIFIED if cited.
- Kernel commit and version details in source 1 are as the post states them. They were not checked upstream.

---


Both papers were downloaded as PDFs into a local scratch folder and read in full as extracted text (`dapper.txt`, `cpi2.txt`). Figures were read only through their captions; the numbers drawn inside the plots did not survive text extraction.

---

## 1. Dapper

**Citation:** Benjamin H. Sigelman, Luiz André Barroso, Mike Burrows, Pat Stephenson, Manoj Plakal, Donald Beaver, Saul Jaspan, Chandan Shanbhag. *Dapper, a Large-Scale Distributed Systems Tracing Infrastructure.* Google Technical Report dapper-2010-1, April 2010.
**Page read:** https://research.google/pubs/dapper-a-large-scale-distributed-systems-tracing-infrastructure/ which links the PDF at http://research.google.com/archive/papers/dapper-2010-1.pdf (14 pages).
**Read every section?** Yes: abstract, sections 1 to 9, acknowledgments and references. Figures 1 to 7 were seen through their captions only.

### What it actually says
- **Goals (§1):** Dapper had three goals: low overhead, application-level transparency and scalability. It also aims to deliver trace data within about a minute. Dapper itself is meant to narrow down an investigation. It is not meant to replace other tools: other tools then "can be applied locally" (§1).
- **Data model (§2.1):** A trace is a tree of spans. Every span has a 64-bit trace id, span id and parent id. An RPC span holds annotations from both the client and the server. For clock skew, the RPC send and receive order gives an upper and a lower bound on server timestamps.
- **Instrumentation (§2.2):** Dapper instruments only three things. The trace context lives in thread-local storage. Callbacks in the shared control-flow library carry the trace context across async work. The single RPC framework is wrapped. Programs that use raw TCP sockets are not traced (§3.2).
- **Annotations (§2.3, §3.3):** Developers can add timestamped text annotations and key-value annotations, with a configurable upper bound on annotation volume per span. "70% of all Dapper spans and 90% of all Dapper traces have at least one application-specified annotation" (§3.3).
- **Out-of-band collection (§2.5, §2.5.1):** Spans are written to local log files. Dapper daemons pull them and write them to Bigtable, one row per trace and one column per span. Median collection latency is "less than 15 seconds". The p98 latency is bimodal: under two minutes about 75% of the time, "many hours" about 25% of the time. The paper gives two reasons for collecting out of band. Data sent in-band in RPC headers would dwarf small responses and bias results. In-band collection also assumes perfectly nested RPCs, which middleware breaks.
- **Generation overhead (§4.1):** Creating and destroying a root span costs 204 ns, a non-root span 176 ns. An annotation on an unsampled span costs about 9 ns; on a sampled span, 40 ns. These were measured on a 2.2 GHz x86 server. Writing to local disk is the most expensive operation; it is coalesced and asynchronous.
- **Collection overhead (§4.2, Table 1):** The daemon never uses more than 0.3% of one core; Table 1 shows 0.125% to 0.267% under heavy load testing. The daemon runs at the lowest kernel scheduler priority. A span averages 426 bytes. Trace data is "less than 0.01%" of Google production network traffic.
- **Effect on production (§4.3, Table 2, web search cluster):** At a 1/1 sampling rate, average latency rises 16.3% and throughput falls 1.48%. At 1/16 the figures are +2.12% and −0.08%; at 1/1024, −0.20% and −0.06%. The experimental error is 2.5% for latency and 0.15% for throughput. Penalties at sampling rates below 1/16 fall within that error. A rate of 1/1024 still gives enough data for high-volume services.
- **Sampling, adaptive sampling and second-stage sampling (§4.4 to §4.6):** The first version sampled uniformly at about 1 in 1024. Low-traffic services miss events at that rate, so Google was deploying (not yet deployed) adaptive sampling. It is parameterized by a target number of sampled traces per unit time, and the probability used is recorded with each trace. Rates can be "as low as 0.01%" for high-traffic services (§4.5). A second round of sampling at collection time hashes the trace id to z in [0,1], so it keeps or drops whole traces. This keeps the write volume (the paper says more than 1 TB per day of sampled data) below the Bigtable write limit. **All of this sampling is decided by trace id or by rate. None of it depends on latency.** There is no tail-based or "keep the slow ones" sampling.
- **Tools and use cases (§5, §6):** The tools include the DAPI (by trace id, bulk MapReduce, and a composite index by service, host and time) and a web UI that sorts execution patterns by a cost metric. In the long-tail study (§6.3), "most of the slow Universal Search traces experienced network degradation along their critical path" (Figure 7). For firefighting (§6.5), the paper says Dapper is weak for shared storage until bulk analysis can finish within 10 minutes.
- **Limitations (§7, "Other Lessons Learned"):**
  - *Coalescing effects:* when requests are batched, a traced request "can be blamed for a deceptively large unit of work". Only one of the batched requests appears responsible, because each trace has a single trace id.
  - *Tracing batch workloads:* batch jobs need a different unit of work, such as a key range or a MapReduce shard.
  - *Finding a root cause:* Dapper shows *which part* of the system is slow but not always *why*. One example is requests queued ahead of the traced one. The paper suggests queue-size annotations or ProfileMe-style paired sampling.
  - *Logging kernel-level information:* quoted below.

### The kernel-level hook (verified)
§7, "Logging kernel-level information": "Detailed information about kernel-visible events would sometimes be useful in root cause determination."

The same paragraph says Google had tools to trace or profile the kernel, but tying their output to a user-level trace context was hard to do "in a general and unobtrusive manner". The fix being investigated was to snapshot a few kernel activity parameters *from user level* and attach them to the active span. That is the reverse of Lantern's direction: Lantern captures in the kernel and joins to spans outside the request path.

### What it leaves open that Lantern could address
1. **Joining kernel evidence to spans.** §7 names this as unsolved. eBPF (which did not exist in this form in 2010) plus the socket 5-tuple, pid/tid and time give a general, unobtrusive join path.
2. **Why, not just where.** §7 "Finding a root cause" says Dapper shows where a request was slow but not always why. Lantern's verdict (retransmit, DNS, conntrack, run-queue) is exactly a "why" for each layer.
3. **Programs on raw TCP sockets** (§3.2) are invisible to Dapper. Kernel probes see them anyway.
4. **Latency-aware retention.** Dapper's sampling ignores latency. Keeping kernel context for slow traces is a real addition, with the caveat below.
5. **Queueing behind other requests** (§7). Run-queue wait is one kernel-visible form of "other work ahead of me".

### Does our claim hold?
- "Dapper = cheap per-request tracing through sampling": **holds.** It is the paper's central overhead argument (§2.4, §4.3, §4.4).
- "We add kernel context only to sampled or slow traces, so cost stays bounded": **half holds.**
  - (a) The paper itself names kernel-level information as a limitation and future work (§7), so this is a strong, honest hook.
  - (b) "Cost stays bounded" is weaker than it sounds. Dapper's cost scales with the number of sampled traces because instrumentation sits on the request path. eBPF probes fire on *every* kernel event (every `sched_switch`, every retransmit), whether or not the span is sampled. The kernel cannot know at event time whether a span will turn out slow. Sampling therefore limits only the join, storage and export costs, not the probe cost. Run-queue wait from sched tracepoints is high-frequency; retransmits and conntrack drops are rare.
  - (c) "Slow traces" means tail-based selection. Dapper does not do that. It is an OTel tail-sampling idea, not Dapper's.
- **Corrected one-liner for the "what we add" column:** *"Dapper names kernel-level info as an open limitation (§7). We attach kernel evidence to spans from outside the request path. Probes run on every event with in-kernel aggregation; only sampled or slow spans are joined and exported, so join and export cost follows the sample rate and probe cost is measured separately."*

### 3 hard questions a Dapper author would ask
1. **Coalescing and multiplexing (§7):** "One TCP retransmit on a shared HTTP/2 or gRPC connection delays every stream on it. Which span gets the verdict? How do you avoid the 'deceptively large unit of work' blame we described?"
2. **Overhead with sampling turned off:** "Our 1/1 sampling cost 16.3% latency (Table 2). What does your agent cost with sched tracepoints on a busy node, given that probes can't be sampled per trace? Show p99 latency and CPU with the agent on and off."
3. **Tail selection and the race:** "To keep 'slow' traces you have to buffer kernel evidence until the span ends, then decide. How long is the buffer, what is its memory bound, and what happens when collection lags? Our p98 collection latency was sometimes many hours (§2.5)."

---

## 2. CPI²

**Citation:** Xiao Zhang, Eric Tune, Robert Hagmann, Rohit Jnagal, Vrigo Gokhale, John Wilkes. *CPI²: CPU performance isolation for shared compute clusters.* Proc. EuroSys '13, April 15-17 2013, Prague. ACM 978-1-4503-1994-2/13/04, pp. 379-391.
**Page read:** https://research.google/pubs/cpi2-cpu-performance-isolation-for-shared-compute-clusters/ The PDF it links (eurosys2013.tudos.org/.../Zhang_2.pdf) now returns 404. I read Google's copy at https://research.google.com/pubs/archive/40737.pdf, which has the same paper and page numbers 379-391.
**Read every section?** Yes: abstract, sections 1 to 10, acknowledgements and references. Figures and tables were read through their captions and text. The values of the two case-study correlation tables (Figure 8a and Figure 11a) were partly recovered from the extracted text.

### What it actually says
- **Problem (§1, §2):** Batch jobs share machines with latency-sensitive jobs. Interference happens in caches and memory paths, which Linux barely isolates. Giving the victim more resources is called wasteful, and the paper says it "might not fix the problem", because the kernel doesn't manage caches or memory controllers (§1). On sharing: 96% of tasks are in jobs with at least 10 tasks, and 87% in jobs with at least 100 (§2).
- **Scope (§2, §3):** CPU interference only. Network and disk are explicitly out of scope. CPI2 does not try to find *which* hardware resource is contended.
- **Metric (§3, §3.1):** CPI = `CPU_CLK_UNHALTED.REF` divided by `INSTRUCTIONS_RETIRED`, counted per cgroup with perf_event in *counting* mode. Each sample covers 10 s, taken once a minute. Total CPU overhead is "less than 0.1%" with no visible latency impact. Saving and restoring counters on a cross-cgroup context switch costs "a couple of microseconds".
- **CPI tracks application behaviour (§3):** The correlation with transactions per second for a 2600-task batch job is 0.97 (Figure 2). The correlation with request latency for a web-search leaf is 0.97 (Figure 3). For individual tasks the correlation is 0.68 to 0.75. It is poor for a search *root* node, because that node's latency depends on other nodes and CPI doesn't capture I/O (Figure 4). CPI has a diurnal pattern, with a coefficient of variation of about 4% (Figure 5).
- **Per-job model (§3.1):** A "CPI spec" (mean and standard deviation) is kept per job and CPU type. It is recomputed every 24 hours (goal: hourly), with the previous day weighted by about 0.9. Jobs with fewer than 5 tasks or fewer than 100 samples per task are skipped. The distribution is skewed right, and GEV fits best (Figure 7: μ = 1.8, σ = 0.16, more than 450k samples).
- **Detection (§4.1):** Detection runs locally on each machine's agent. A sample is an outlier if it is above 2σ (about 5% of samples). Tasks using less than 0.25 CPU-sec/sec are ignored. A task is a victim only after 3 outliers in 5 minutes.
- **Finding the antagonist (§4.2):** CPI2 is passive and does not throttle suspects to test them. Over a 10-minute window it correlates the victim's CPI (relative to its threshold) with each suspect's normalized CPU usage. The score falls in [-1, 1], takes about 100 µs to compute, and at most one analysis runs per second. The threshold is 0.35. The paper admits the method misses *groups* of antagonists that are harmless one by one.
- **Action (§5): it throttles, not just detects.** If the antagonist is batch and the victim latency-sensitive, CPI2 applies CPU hard-capping through CFS bandwidth control (Turner et al.). The example is 25 ms in each 250 ms window. The cap is 0.1 CPU-sec/sec, or 0.01 for best-effort jobs, for 5 minutes. This happens automatically only when CPI2 is confident and the victim is eligible. If the victim's CPI does not improve, it runs another round. Migration (kill and restart elsewhere) is left to operators, because of recompute cost and binary load time. Data goes to Dremel so operators can study it and add anti-colocation hints to the scheduler.
- **Case studies (§6):**
  - Case 1: 57 tenants. Correlation 0.46; the video-processing task was killed manually.
  - Case 2: hard-capping for about 15 min dropped the victim's CPI from about 2.0 to about 1.0, and it rose again after the cap ended.
  - Case 3: a false alarm caused by the victim's own bimodal CPU (top correlation 0.07, so no action). This led to the 0.25 CPU-sec/sec floor.
  - Case 4: throttling barely helped (CPI 1.6 → 1.3). The paper says the right fix was to *migrate the victim*.
  - Cases 5 and 6: antagonists react to capping, by lame-duck mode (threads 8 → 80 → 2) or by exiting.
- **Evaluation (§7):** Measurement is rolled out to all Google production machines. Antagonists are found at "0.37 times per machine-day". Enforcement was *not* widely deployed (deliberately conservative rollout). Accuracy was judged from about 400 manual 5-minute capping trials. Antagonism is not correlated with machine load (Figure 14). In production the true-positive rate is "∼70%" at a correlation of at least 0.35 (Figure 16a). For a true positive, victim CPI falls to 0.52× (production) and 0.82× (non-production) (Figure 15b). The median production victim falls to 0.63×, counting both true and false positives (Figure 16d). L3 misses per instruction correlate 0.87 with the improvement (Figure 15c). The paper suggests declaring an event only at 3σ or more (Figure 16b).
- **Future work (§9):** apply the correlation idea to disk and network I/O; feed antagonist information to the scheduler automatically; replace fixed caps with feedback-driven throttling; use page coloring and cache partitioning.

### What it leaves open that Lantern + Pressure could address
1. **I/O, network and memory-pressure interference**, which CPI2 excludes (§2, §3, §9). PSI has `io` and `memory` stall signals; Lantern's TCP, DNS and conntrack evidence covers the network.
2. **Antagonist-aware placement done automatically** (§5, §9). The paper says Google did not do this yet. A kube-scheduler score plugin is a direct, scoped answer to this future-work item.
3. **Feedback-driven rather than fixed control** (§7.1, §9). PSI-driven HPA is a feedback loop, though it acts on the victim, not the antagonist (see below).
4. **Commodity and open-source setting.** CPI2 needs per-cgroup hardware counters on bare metal. Many cloud VMs expose few or no PMU counters (unverified; check before claiming). PSI is in every kernel from 4.20 with cgroup v2.

### Does our claim hold?
- "CPI2 finds antagonist tasks that slow neighbours on shared machines": **holds, but it understates the paper.** CPI2 also *acts*: it automatically hard-caps the antagonist's CPU through CFS bandwidth control (§5), although wide enforcement was not deployed at writing time (§7).
- "The same question on open-source Kubernetes using a kernel-native signal (PSI)": **does not hold as written. PSI is not a fair stand-in for CPI.**
  - CPI is measured from hardware counters and goes up when the victim is *on CPU but running slowly*, for example because of cache or memory-bandwidth contention. That is exactly CPI2's target, and L3 misses explain the improvement (correlation 0.87).
  - PSI measures *time spent waiting*: runnable but not running (cpu), stalled on reclaim or refault (memory), or blocked on I/O (io). A cache-thrashing neighbour leaves the victim's `cpu.pressure` near zero, so **PSI is blind to the exact interference CPI2 was built for.**
  - In the other direction, PSI sees run-queue contention, memory stalls and I/O stalls, which CPI2 explicitly leaves out. The two signals complement each other; neither replaces the other.
  - Also, Pressure *scales the victim* through HPA. The paper argues that adding resources to the victim is wasteful and may not fix the problem (§1); its own answer is to throttle the antagonist. The scheduler score is closer to CPI2's antagonist-aware-placement future work.
- **Corrected one-liner for the "what we add" column:** *"CPI2 detects CPU-cache interference with hardware counters and caps the antagonist. Pressure covers the kinds of contention CPI2 leaves out (run-queue, memory and I/O stalls) with PSI on stock Kubernetes. It uses them for scaling and for interference-aware placement, which the paper lists as future work (§9)."*
- If Lantern is to claim antagonist *identification*, it needs CPI2's correlation step: neighbour CPU or I/O usage set against the victim's PSI. Otherwise say "detect pressure" and do not say "find antagonists".

### 3 hard questions a CPI² author would ask
1. **Wrong signal for the problem:** "Our worst cases were cache and memory-bandwidth antagonists (L3 misses explain the gain, 0.87). How does `cpu.pressure` see a neighbour that thrashes L3 while the victim stays on CPU? Show an injected cache-thrash fault and what PSI reports."
2. **Treating the victim instead of the cause:** "We argued that giving victims more resources is wasteful and may not help (§1). Why does Pressure scale the victim with HPA instead of throttling the antagonist? New replicas may land next to the same noisy batch pod. What is your false-scale-up rate?"
3. **False positives and self-inflicted signals:** "Case 3 was a victim's own bimodal load, and production true positives were only about 70% even with 400 trials. What is your baseline per workload, your noise floor (a minimum-usage filter like our 0.25 CPU-sec/sec), and your measured true and false positive rates for 'layer at fault' and for scaling decisions?"

---

## Notes for the planning doc
- Safe citations: every number above comes with its section, table or figure. They are the papers' own numbers and can be quoted as such. They are not Lantern measurements.
- Avoid: "Dapper samples slow traces" (it does not); "CPI2 only detects" (it throttles); "PSI is the kernel-native CPI" (it measures a different thing).
- Unverified items (not from these papers): PMU availability on cloud VMs, and the exact PSI kernel version and cgroup v2 semantics. Check the kernel's PSI documentation before writing about them.

---


Reviewed 2026-12-20 for Lantern + Pressure planning. All three were read in full: both PDFs as extracted text including figure captions and footnotes, and the SRE chapter as stripped HTML including its sidebars and footnotes. Figure images themselves were not inspected, only their captions. Local copies are in a local scratch folder (`borg.txt`, `autopilot.txt`, `sre/sre.txt`).

---

## 1. Borg

**Citation:** A. Verma, L. Pedrosa, M. Korupolu, D. Oppenheimer, E. Tune, J. Wilkes. "Large-scale cluster management at Google with Borg." EuroSys 2015. doi:10.1145/2741948.2741964.
**URL read:** https://research.google.com/pubs/archive/43438.pdf (linked from https://research.google/pubs/large-scale-cluster-management-at-google-with-borg/). The 2015-04-23 errata page was also read.
**Read in full:** yes.

### What it says
- **Workload (§2.1):** There are two kinds of work. Long-running services handle latency-sensitive requests ("a few µs to a few hundred ms"). Batch jobs run for seconds to days and are "much less sensitive to short-term performance fluctuations".
- **Prod vs non-prod (§2.1, §2.5):** The priority bands, from high to low, are monitoring, production, batch and best effort. "Prod" means the monitoring and production bands. Tasks inside the production band cannot preempt each other, which avoids preemption cascades. In a representative cell, prod is allocated ~70% of CPU and uses ~60% of it; it is allocated ~55% of memory and uses ~85% of it.
- **Sharing is the norm (§5.2):** 98% of machines in shared cells run both prod and non-prod tasks at the same time, and 83% across all Borg machines. Splitting prod from non-prod would need 20–30% more machines in the median cell. Fig. 5: "segregating prod and non-prod work would need 20–30% more machines in the median cell".
- **Interference measured, and found small on average (§5.2):** The paper measured CPI on ~12,000 prod tasks over a week, using 5-minute windows. Adding one task to a machine raises other tasks' CPI by 0.3%. Raising machine CPU usage by 10% raises CPI by less than 2%. These correlations explain only 5% of CPI variance. Mean CPI was 1.58 in shared cells vs 1.53 in dedicated ones, about 3% worse. The Borglet ran 1.19× faster in dedicated cells. Conclusion: sharing "doesn't drastically increase the cost", and the CPU slowdown is outweighed by the machines saved. CPI² (Zhang et al., EuroSys 2013) is cited as [83] for "specific interference patterns" but is not described.
- **Resource reclamation (§5.5):** A task's *reservation* is an estimate of what it will actually use, recomputed every few seconds. It starts at the limit. After 300 s it decays toward usage plus a safety margin, and it rises quickly if usage exceeds it. Prod tasks are scheduled against limits, so they never rely on reclaimed resources. Non-prod tasks are scheduled into reclaimed space. If the reservation guesses are wrong, Borg kills or throttles non-prod tasks, never prod ones. About 20% of the workload runs in reclaimed resources in a median cell. A 4-week live experiment (Fig. 12) found a "medium" safety margin raised OOMs only slightly, so Google rolled it out to other cells.
- **Scheduling and scoring (§3.2):** There are two steps: a feasibility check, then a score. The score mostly minimises the number and priority of preempted tasks. It also prefers machines that already have the task's packages, spreads tasks across failure and power domains, and mixes high- and low-priority tasks on a machine "to allow the high-priority ones to expand in a load spike". E-PVM ("worst fit") spreads load and leaves headroom but fragments the cell. "Best fit" packs tightly and penalises bad estimates and bursty jobs; 20% of non-prod tasks request less than 0.1 cores. The current hybrid reduces "stranded resources" and packs 3–5% better than best fit. Scheduling scales through score caching, equivalence classes and relaxed randomization.
- **Performance isolation (§6.2):** Early Borglets checked usage after the fact, and rogue tasks still hurt their neighbours. Users padded their requests to avoid neighbours, and some asked for dedicated machines. Now every task runs in a cgroup. Even so, "occasional low-level resource interference (e.g., memory bandwidth or L3 cache pollution) still happens".
- **Latency-sensitive (LS) appclass (§6.2):** High-priority LS tasks can starve batch tasks "for several seconds at a time". When a compressible resource such as CPU or disk I/O runs short, Borg throttles, favouring LS. When a non-compressible resource such as memory or disk space runs short, it kills tasks from lowest to highest priority. If throttling doesn't help, Borgmaster moves tasks off the machine.
- **CPU-level tools (§6.2):** LS tasks can reserve whole physical cores. Batch tasks get tiny CFS shares. CFS bandwidth control is applied to greedy LS tasks so they don't starve batch for minutes. Google's CFS is tuned: extended per-cgroup load history, LS can preempt batch, and the scheduling quantum shrinks when several LS tasks are runnable. Cpusets are used sparingly.
- **Run-queue delay is measured (Fig. 13):** The figure shows how often a runnable thread waited more than 1 ms for a CPU, plotted against machine CPU utilization, split into LS and batch. Threads waited more than 5 ms "only a few percent of the time" and almost never longer. Data is one cell, December 2013.
- **Memory (§6.2):** A user-space loop in the Borglet assigns memory based on predicted usage (prod) or memory pressure (non-prod) and handles kernel OOM events. Slack CPU above the limit is allowed by default; 5% of LS tasks turn it off. Slack memory is off by default, but 10% of LS and 79% of batch tasks turn it on.
- **Lessons (§8.2):** "Introspection is vital": debugging information is shown to every user, and self-help is the first step of debugging. Vertical and horizontal autoscaling exist as separate services around the Borgmaster "kernel".

### What it leaves open
- It never describes how the residual interference (L3, memory bandwidth) is detected or fixed per task. That work is deferred to CPI² [83], which **I have not read: UNVERIFIED**.
- There is no per-request or per-RPC attribution. Interference is measured as CPI per task in 5-minute windows. Networking (retransmits, DNS, conntrack) is not discussed as an interference source at all.
- The score has no term for contention or pressure. Placement is driven by preemption cost, packages, spreading and packing, not live congestion on the node.
- Fig. 13's run-queue delay is one cell over one month in 2013, aggregated. It is not tied to request latency.

### Does our claim hold?
- "Batch and serving share machines": **holds.** Cite §5.2: 98% of machines in shared cells, 83% fleet-wide.
- "That sharing is exactly where noisy neighbours come from": **overstated.** Borg's own data says the average CPU cost of sharing is about 3% CPI and explains only 5% of variance. Google answers with cgroups, the LS appclass, a tuned CFS, core reservation and CPI², and its own paper still admits residual interference.
- **Corrected one-liner:** "Borg runs batch and serving work on the same machines (98% of machines in shared cells, §5.2) and fights the resulting interference with cgroups, a latency-sensitive class and a tuned CPU scheduler (§6.2). The average cost is small (about 3% CPI), but residual interference from L3 cache and memory bandwidth remains. Lantern targets the residual cases where one request is slow and the cause is on the node."
- **Credit to give:** Borg already measures run-queue delay against machine utilization (Fig. 13), throttles compressible resources before killing, and protects LS over batch. Pressure's "keep latency-critical pods off congested nodes" overlaps Borg's LS treatment and CPI². Lantern's new parts are per-request attribution and network-layer evidence, not the idea of handling noisy neighbours.

### Hard questions an author would ask
1. "We measured sharing at about 3% CPI on average. What fraction of your slow spans actually have a node-local cause, and how did you measure that without a CPI baseline?"
2. "Kubernetes already has QoS classes, CPU manager static policy and CFS quota. Why isn't the fix a stronger isolation primitive, as in §6.2, instead of moving pods with a scheduler score?"
3. "Your run-queue-wait evidence is what our Fig. 13 aggregates. What threshold makes it 'at fault' for a single request, given that waits above 1 ms happen a few percent of the time on healthy machines?"

---

## 2. Autopilot

**Citation:** K. Rzadca, P. Findeisen, J. Swiderski, P. Zych, P. Broniek, J. Kusmierek, P. Nowak, B. Strack, P. Witusowski, S. Hand, J. Wilkes. "Autopilot: workload autoscaling at Google." EuroSys 2020. doi:10.1145/3342195.3387524.
**URL read:** The Google Research page (https://research.google/pubs/autopilot-workload-autoscaling-at-google-scale/) has no PDF link, and ACM returned HTML. I read a course-reading copy of the published camera-ready: https://homepages.dcc.ufmg.br/~cunha/teaching/20221/cloudcomp/readings/10-readings/rzadca20autopilot.pdf. It has 16 pages, EuroSys '20 headers and the same DOI.
**Read in full:** yes.

### What it says
- **Goal (abstract, §3):** Cut *slack* (limit minus usage) without causing OOMs or CPU throttling. Autopilot is three closed-loop controllers per job: horizontal (task count), vertical CPU and vertical memory. There is no learning across jobs (§3.1). Each cluster has its own Autopilot; recommenders run as jobs with 3 replicas, and an actuator passes their output to the Borgmaster.
- **Input signal (§3.2.1):** Raw per-task usage is sampled every 1 s and aggregated into 5-minute histograms of ~400 buckets. For memory only the 5-minute peak is kept. Per-task histograms are summed into one per-job histogram, and all tasks get the same limit.
- **Moving-window recommender (§3.2.2):** Uses exponential decay with half-lives of **12 h for CPU and 48 h for memory**. Limits rise quickly and fall slowly.
  - CPU: batch uses the average. Serving uses p95 or p90 of *load-adjusted* usage.
  - Memory: low OOM tolerance uses p98. Minimal tolerance uses the max. Intermediate tolerance uses max(p60, 0.5×max).
  - Post-processing adds a 10–15% safety margin, then takes the max recommendation over the **last hour**.
- **ML recommender (§3.2.3):** An ensemble of arg-min models, each with its own decay rate and safety margin. Each model scores candidate limits by overrun cost, underrun cost and a penalty for changing the limit. The best model is picked by decayed historical cost, with a penalty for switching models. It is described as bandit-like, but every arm can be observed except when an OOM hides the outcome. The five hyperparameters are tuned offline by parameter sweeps over traces.
- **Horizontal autoscaling (§3.3):** Two signal options:
  - **CPU utilization:** an averaging window (**default 5 min**), a horizon T (**default 72 h**), a statistic (max or p95) over the last T samples, and a target utilization r*. The raw recommendation is n = r_S/r*.
  - **Target size:** a user-defined function of monitoring data. Examples are p95 request-handling time for a queueing job, or the file space a filesystem server manages.
  - Owners usually tune for p95 latency, either directly through target size or indirectly by adjusting r* and watching latency.
- **Horizontal smoothing (§3.3):** Downscaling is deferred over T_d ("roughly 40% use 2 days; and 35% use 3 days") while "upscaling is immediate". Slow decay removes tasks every 5 min so the count halves over 1 h (98% of jobs use this default). There are also options to ignore small changes and to cap how many tasks can be starting at once. §7 calls this "a reactive horizontal autoscaler".
- **CPU and memory enforcement (§2.3):** A task may use CPU above its limit when contention is low, measured by machine CPU utilization. Under contention, limits are enforced and tasks are throttled. Memory limits are hard (OOM kill) or soft (killed only when the machine is under memory pressure). Autopilot moves all its jobs to soft limits.
- **Slack results (§4.2, 20k-job sample, one month):** Average relative slack is 60% with manual hard limits, 46% with manual soft limits, 31% with the moving window and 23% with ML. Absolute slack is more than 12,000 machines' worth for 10k manual jobs vs fewer than 500 for Autopiloted jobs. For 500 jobs that migrated, average slack fell from 75% to 20% (median 84% to 17%), and wasted capacity fell from 1,870 machines to 162, saving 1,708.
- **OOM results (§4.3):** More than 99.5% of Autopilot job-days have no OOM. Relative OOMs per task-day: ML 0.013, moving window 0.002, manual hard 0.069 (98.7% of job-days OOM-free), manual soft 0.019 (97.5% OOM-free). Job-days *seriously* hit by OOMs (Table 2): hard 807–931, soft 945–1235, window 120–152, ML 98–118. That is the "factor of 10" in the abstract. In the migrated sample, job-days with an OOM fell from 348 to 48.
- **Limit changes (§4.4):** Manual jobs change limits about 0.001 times per job-day. Autopilot makes no change on about 70% of job-days, and the 99th-percentile job-day sees 6–7 changes. Finding a new place for an evicted task takes "a few tens of seconds".
- **Cold start (§4.5):** Jobs younger than a day have much higher slack. Even at 14 days, slack is above steady state.
- **Adoption (§5, §6):** Autopiloted jobs are over 48% of fleet usage. Rollout went offline simulation, then dry run, then A/B test, then cluster-by-cluster deployment. Limits are shown even for jobs not on Autopilot. Small jobs (up to about 10 machines) and all new jobs were migrated automatically. Custom recommenders managed 13% of fleet resources within 3 months. 88% of batch jobs by CPU use Autopilot.
- **Key line for Pressure (§7):** Autopilot "refrains from building a job performance model". It also "does not need to consider performance problems from so-called noisy neighbors as Borg handles them through a special mechanism [38]", where [38] is CPI².

### What it leaves open
- No reaction-time numbers for horizontal scaling in seconds. The default CPU averaging window is 5 min, and the paper gives no end-to-end time from load change to new task serving.
- No contention, pressure or PSI-like signal. CPU "contention" appears only as machine-level utilization that decides whether limits are enforced.
- Horizontal autoscaling is not evaluated at all. Section 4 covers only vertical memory scaling, and CPU results are deferred to "Borg: the Next Generation" [31].
- How vertical and horizontal loops interact on the same job is not analysed.

### Does our claim hold?
- "Sets limits and replica counts from usage history": **half right.**
  - **Vertical:** history-based, with 12 h and 48 h half-lives and a 1-hour max hold.
  - **Horizontal:** *reactive* on the way up. The statistic over a 72 h horizon includes the latest 5-minute sample, and "upscaling is immediate". It is history-damped only on the way down, with T_d of about 2–3 days and a 1-hour halving decay.
  - It can also use a custom latency or business signal through target size.
  - So "from usage history" undersells the horizontal side, and the paper calls it reactive itself.
- "Pressure reacts to contention within seconds": the paper offers no comparison point in seconds. Autopilot's granularity is 5-minute samples. "Within seconds" is a claim about Pressure that must be measured: write it as `[X] s` until `bench/results/` has the number.
- "Works next to history-based sizing, not instead": **holds, and the paper supports it.** Autopilot deliberately leaves noisy neighbours to a node-level mechanism (CPI²), which is the division of labour Pressure would sit in.
- **Corrected one-liner:** "Autopilot sets per-task limits from decayed usage history (half-lives of 12 h for CPU and 48 h for memory, §3.2.2). It sets replica counts from CPU utilization or a custom signal: scale-up is immediate, scale-down is deferred for days (§3.3). It explicitly leaves noisy neighbours to Borg's node-level mechanism (§7). Pressure adds a per-pod contention signal at [X]-second granularity next to such sizing, not instead of it."

### Hard questions an author would ask
1. "We kept interference out of the autoscaler on purpose and handled it on the node. If the problem is a noisy neighbour, why is adding replicas the right fix? New replicas can land on the same congested node, and scaling out hides the antagonist instead of throttling it."
2. "Your PSI-driven HPA and VPA/history sizing are two controllers acting on the same pods. How do you avoid oscillation? What is your equivalent of our deferred downscaling and change penalty, and how many replica changes per pod-day do you cause?"
3. "PSI rises with legitimate load as well as with interference. How do you tell 'my own load grew' (scale out) from 'a neighbour is stealing CPU' (move or throttle), and what fraction of your scale-ups were the wrong kind?"

---

## 3. SRE book, Chapter 12 "Effective Troubleshooting"

**Citation:** C. Jones, "Effective Troubleshooting," ch. 12 in B. Beyer, C. Jones, J. Petoff, N. R. Murphy (eds.), *Site Reliability Engineering*, O'Reilly, 2016. The sidebar "Negative Results Are Magic" is by R. Bosetti, edited by J. Wendt.
**URL read:** https://sre.google/sre-book/effective-troubleshooting/
**Read in full:** yes. I read the full page HTML with tags stripped, including footnotes 58–76. The images for Figures 12-1 to 12-6 were not viewed; I worked from their captions and the surrounding text.

### What it says
- **Model:** Troubleshooting is the hypothetico-deductive method. You hypothesise causes from observations plus system knowledge, then test them. There are two ways to test: compare the observed state against the theory, or "treat" the system with a controlled change. Fixing the proximate cause "needn't always wait for root-causing".
- **Steps named in the text:** **Problem Report → Triage → Examine → Diagnose → Test and Treat → Cure**, followed by corrective action and a postmortem.
  - *Problem report:* expected behaviour, actual behaviour, how to reproduce. File a bug for every issue in a searchable system rather than reporting to a person.
  - *Triage:* "Stopping the bleeding should be your first priority" (divert traffic, drop load, disable subsystems). Preserve evidence such as logs. The pilot analogy: first, fly the plane.
  - *Examine:* metrics and time series, logging, request tracing through the stack ("tools such as Dapper"), and exposing current state.
  - *Diagnose:* simplify and reduce, inject known test data, divide and conquer or bisect, ask what/where/why (like the Five Whys), check "what touched it last", and build specific diagnosis tools ("Google SREs spend much of their time building such tools").
  - *Test and treat:* design tests with mutually exclusive outcomes, run them most-likely-first while weighing risk, and watch for confounders, side effects and tests that are only suggestive. Take notes.
  - *Cure:* prove the cause, which in production is often only "probable causal factors" because systems are complex and path-dependent. Write the postmortem.
- **Pitfalls (listed):**
  1. Looking at irrelevant symptoms or misreading metrics.
  2. Not knowing how to change the system safely to test a hypothesis.
  3. Improbable theories, or assuming a past cause has recurred ("horses not zebras", Occam, but also Hickam's dictum in fn 62).
  4. Spurious correlations, from coincidence or a shared cause. Example: a power outage causes both packet loss and disk failures. The more metrics you watch, the more coincidental correlations appear.
- **Telemetry and logging specifics:**
  - Keep text logs for live debugging and structured binary logs for later analysis.
  - Make verbosity changeable on the fly. Sample, e.g. 1 in 1,000 operations.
  - Provide a selection language such as "operations that took longer than 10 ms".
  - Expose current state: server endpoints showing recent RPC samples and per-RPC error and latency histograms. Borgmon can trace a computed value step by step back to its source metrics.
- **"Making troubleshooting easier":**
  - Build observability (white-box metrics and structured logs) into each component from the start.
  - Design observable interfaces between components.
  - Use a unique request ID throughout the RPCs, so upstream and downstream log entries can be matched.
  - Simplify, control and log changes.
- **Worked examples:**
  - *Shakespeare:* a black-box probe fails. A curl returns a 502 with an `X-Request-Trace` header listing the backends, which rules out the frontend and load balancer.
  - *Spanner:* high latency traced to CPU, then to log sorting, then to a backtracking regex. The fix is RE2.
- **App Engine case study:**
  - Symptoms: latency up nearly 10× (p50, p95 and p99 shown); CPU and instance count roughly 4×. Traffic was unchanged, no pushes were in flight, and no other apps were affected.
  - Red herring: the `merge_join` correlation pointed to indexing. It was disproved because static content was slow too.
  - Dapper showed a ~250 ms gap before the first RPC. Dapper "can only trace RPC calls", and SRE does not profile customer code, so the gap could not be explained.
  - Mitigation: move to the most CPU-rich instance type so the launch could ship.
  - Root cause: an access-control bug created a whitelist object on one path. A security scanner made thousands of them in half an hour, and every request then scanned them linearly in memory.

### What it leaves open
- No kernel or OS-level evidence (scheduler delay, network retransmits, DNS) appears in the Examine toolkit. The tools are metrics, logs, tracing and state endpoints.
- No method for *automatically* naming the faulty layer. Diagnosis is a human process.
- It is explicit that tracing cannot see work that makes no RPCs. The chapter shows the gap but offers no tool for it.
- The time spent in each step is not measured.

### Does our claim hold?
- "triage → examine → diagnose → test → cure": **nearly right.** The chapter's sequence starts with a **Problem Report**, and the fourth step is **"Test and Treat"**. Cure ends with a postmortem.
- "Lantern speeds up examine and diagnose": **reasonable, but needs a caveat.**
  - It fits *Examine*: more telemetry, joined to traces the way the chapter recommends with request IDs.
  - It fits *Diagnose* under "simplify and reduce" (ruling layers in or out) and "specific diagnoses" tools.
  - But the chapter's lead pitfall is spurious correlation. Joining a retransmit to a slow span is a correlation, and the merge_join story is exactly that trap. Lantern's verdict should feed *Test and Treat* as a ranked hypothesis, not be presented as the cure.
  - "Speeds up" is an unmeasured claim. Use `[X]` until a benchmark shows time-to-diagnosis.
- **Corrected one-liner:** "The SRE book's process is problem report → triage → examine → diagnose → test and treat → cure (ch. 12). Lantern adds kernel evidence to Examine and rules layers in or out during Diagnose. Its verdict is a hypothesis for Test and Treat, not proof, because the chapter's main pitfall is spurious correlation."
- **Useful hook from the case study:** the App Engine 250 ms gap was in-process CPU work with no RPCs, which Dapper could not see. Lantern should handle the same case honestly. If run-queue wait, retransmits, DNS and conntrack are all clean, the verdict should be "in-app compute (no node-layer evidence)", not a forced network or node blame. That case is worth adding as a fault-injection scenario.

### Hard questions an author would ask
1. "How do you keep Lantern from becoming our merge_join red herring? What is your false-attribution rate when a retransmit happens during a span but didn't cause the delay? Shared cause and coincidence are both listed pitfalls."
2. "Triage says stop the bleeding first. Does Lantern help the responder in the first five minutes (which layer to route around), or only afterwards?"
3. "Our case study's gap had no RPCs and no kernel events. What does Lantern say then, and does it ever say 'I don't know'?"

---

## Summary of corrections for PROJECT-IDEAS.md / DESIGN.md

| Source | Our claim | Verdict | Use instead |
|---|---|---|---|
| Borg §5.2, §6.2 | sharing → noisy neighbours | Overstated | Sharing is near-universal (98%). Borg measures its average cost as small (about 3% CPI) and fights it with cgroups, LS class, tuned CFS and CPI²; residual L3 and memory-bandwidth interference remains. Lantern targets per-request residual cases. |
| Autopilot §3.2–3.3, §7 | sizes limits and replicas from history | Half right | Vertical uses history (12 h / 48 h half-lives). Horizontal reacts to CPU use or a custom signal: immediate scale-up, scale-down deferred for days. Noisy neighbours are deliberately left to a node mechanism. Pressure's "seconds" is `[X]` until measured. |
| SRE ch. 12 | triage → examine → diagnose → test → cure | Minor fix | Problem report → triage → examine → diagnose → test and treat → cure. Lantern helps Examine and Diagnose. Its verdict is a hypothesis, because spurious correlation is the main pitfall. |

**Unverified, cited only through these papers:** CPI² (Zhang et al., EuroSys 2013), "Borg: the Next Generation" (Tirmazi et al., EuroSys 2020), Dapper (Sigelman et al., 2010). None were read here. Do not make claims about their contents without reading them.

---

# Newer posts and papers (searched 2026-12-20)


What "read" means here: READ = I read the full text, or the full relevant sections in a PDF I extracted. PARTIAL = I read part of it, and the notes say which part. UNVERIFIED = I saw only the title or a search snippet, so don't cite what it says.

## The four key questions

1. **Does DeepFlow already join eBPF network data to traces on Kubernetes?** Yes, mostly. The SIGCOMM 2023 paper says the kernel lets DeepFlow "retrieve network metrics, such as TCP retransmissions, and attach them to traces." It installs with Helm on one or more Kubernetes clusters, adds Kubernetes tags to spans, and accepts OTel spans over OTLP. But the operator still finds the cause by hand: in its case study, users did "metric-by-metric analysis of some specific traces." The paper shows no automatic verdict for each slow span and no CPU run-queue or throttling evidence. ChainScope (CoNEXT 2026) also measured that DeepFlow gets parent-child span links wrong under high concurrency.
2. **Does OBI (formerly Beyla) emit network metrics joined to spans?** It emits network metrics (TCP RTT, retransmits, connection and socket I/O metrics, byte and packet counters) as **separate flow metrics between services**. Neither the docs nor the v1.0 post says they are attached to spans. Neither mentions run-queue or CPU-scheduling data. OBI reached v1.0.0 in 2026.
3. **Is there already a PSI-driven HPA, KEDA scaler or scheduler Score plugin?** I found none. The closest work:
   - an OpenShift descheduler profile that uses node PSI to evict pods and taint nodes (Red Hat, Dec 2024; upstream PR #1555, merge status unknown). Its author deliberately chose not to write a Trimaran-style scheduler plugin.
   - KEP-5394, PSI node conditions (alpha in v1.36, gate `PSINodeCondition`). It works as a NoSchedule taint, which is a filter, not a score, and it ships with no CPU condition in alpha.
   - Trimaran (TargetLoadPacking and LoadVariationRiskBalancing) scores on utilization from metrics-server, Prometheus or SignalFx. I found no PSI support.
   - Koordinator's koordetector treats PSI as a node interference signal. I didn't read its source.
   - GKE's AutoscalingMetric CRD (custom Pod metrics need GKE 1.37) could carry a PSI metric, but its docs never mention PSI.
4. **What is the status of Kubernetes PSI metrics?** KEP-4205 went alpha in v1.33, beta in v1.34, and GA in v1.36 (implemented 2026-04-29). The `KubeletPSI` gate is locked on in v1.36. The metrics are on `/metrics/cadvisor`:
   - `container_pressure_{cpu,memory,io}_{waiting,stalled}_seconds_total`
   - the Summary API `/stats/summary` field `PSIStats` (`.node.cpu.psi`, `.pods[].cpu.psi`, `.pods[].containers[].cpu.psi`)

   The KEP says these metrics are for monitoring only and that Kubernetes does not use them to make workload decisions.

## The finds

### 1. Network-Centric Distributed Tracing with DeepFlow (SIGCOMM 2023)
- Publisher: ACM SIGCOMM 2023 (Shen et al., SJTU + Yunshan Networks), published 2023-09
- URL: https://mmlab.snu.ac.kr/wp-content/uploads/2025/06/5BSIGCOMM27235D20Network-Centric20Distributed20Tracing20with20DeepFlow20Troubleshooting20Your20Microservices20in20Zero20Code-20250609-073054.pdf (DOI 10.1145/3603269.3604823)
- READ: intro, production case studies, conclusion, and searched the rest (PDF extracted)
- What it says:
  - Kernel hooks (kprobes, tracepoints, uprobes) plus packet capture build spans that cover the network path with no code changes. Spans are matched by TCP sequence number to link client and server.
  - TCP retransmissions are "attached to traces." Metrics and traces are linked by shared tags (Kubernetes node, service and pod).
  - Runs on Kubernetes via Helm and ingests OTel spans.
  - Root cause is still found by a person reading the trace ("metric-by-metric analysis"). The paper has no automatic verdict naming the faulty layer, and no run-queue or CFS throttling evidence.
- Gap: **It shrinks Lantern's gap the most.** The idea of joining kernel network data to traces on Kubernetes is already published. Lantern can't claim the join. It can only claim an automatic, rule-based verdict for each slow span, with CPU scheduling evidence included.

### 2. OpenTelemetry eBPF Instrumentation reaches v1.0.0
- Publisher: OpenTelemetry blog, 2026 (no exact date on the page)
- URL: https://opentelemetry.io/blog/2026/obi-v1-release/
- READ
- What it says:
  - First stable OBI release. Adds "network measurements such as TCP retransmissions and failed connections" and experimental runtime metrics.
  - Says nothing about attaching network data to spans, and nothing about CPU, scheduling or run queue.
- Gap: The kernel network signals Lantern collects are now standard, free OBI metrics. Lantern's value moves to the join and the verdict. Lantern should consume OBI spans rather than compete with them.

### 3. OBI documentation (zero-code / OBI)
- Publisher: opentelemetry.io docs, current as of Dec 2026
- URL: https://opentelemetry.io/docs/zero-code/obi/ (also /distributed-traces/)
- READ (main page); PARTIAL (distributed-traces page, search snippet only)
- What it says:
  - Network metrics are "byte and packet counters, TCP RTT, retransmit, connection, and socket I/O metrics" for flows between services. DNS appears as a client protocol.
  - Network-level context propagation is opt-in (`OTEL_EBPF_BPF_CONTEXT_PROPAGATION=all`, per the search snippet).
  - No kernel latency breakdown inside spans.
- Gap: It confirms OBI keeps flow metrics separate from spans. Lantern can be framed as a collector processor on top of OBI or SDK spans that adds kernel evidence to slow spans.

### 4. OpenTelemetry eBPF Instrumentation Marks the First Release
- Publisher: OpenTelemetry blog, 2025 (around Nov 2025 per a DEV post)
- URL: https://opentelemetry.io/blog/2025/obi-announcing-first-release/
- UNVERIFIED (search snippet only)
- What it says: Beyla was donated to OpenTelemetry and renamed OBI.
- Gap: Background only.

### 5. ChainScope: Balancing Accuracy and Overhead in Non-intrusive Distributed Tracing of Microservices
- Publisher: Proc. ACM Netw. (CoNEXT 2026), June 2026, Sun Yat-sen University + Huawei
- URL: https://gallomassimo.github.io/docs/2026Conext.pdf (DOI 10.1145/3808662)
- READ: abstract, intro and root-cause section (PDF extracted)
- What it says:
  - eBPF context propagation inside the kernel, which allows sampling at the trace level. Reports up to 2.2x better accuracy than DeepFlow and Beyla. Tested on Kubernetes and exports OTLP.
  - Its root-cause demo finds *which service* causes tail latency for the slowest 2% of requests. It does not identify which kernel layer.
  - It shows DeepFlow gets parent-child span links wrong under concurrency.
- Gap: The research focus is still on building traces correctly, not on finding the cause inside the kernel. Lantern's verdict for each span is still open ground. "Slowest 2%" is a useful baseline method to borrow.

### 6. Nahida: In-Band Distributed Tracing with eBPF
- Publisher: arXiv 2311.09032 (2023)
- URL: https://www.emergentmind.com/papers/2311.09032
- UNVERIFIED (abstract via search snippet)
- What it says: Tracks requests inside the kernel, including multi-threaded ones; follows over 92% of requests at 1.55-2.1% added latency.
- Gap: Trace construction only. It does not shrink the attribution gap.

### 7. CrossTrace: Efficient Cross-Thread and Cross-Service Span Correlation
- Publisher: arXiv 2508.11342 (Aug 2025)
- URL: https://arxiv.org/html/2508.11342v1
- UNVERIFIED (title only)
- What it says: eBPF span correlation across threads and services.
- Gap: Trace construction only. It does not shrink the attribution gap.

### 8. NRCAC: Non-Intrusive Microservice Root Cause Analysis Framework for Cloud Providers
- Publisher: IEEE INFOCOM 2025 (Zhai, Luo, Liu)
- URL: DOI 10.1109/INFOCOM55648.2025.11044716
- UNVERIFIED (reference entry only)
- What it says: Unknown. The title suggests non-intrusive root cause analysis for cloud providers.
- Gap: **Must read before claiming novelty.** It could be the closest academic competitor for "non-intrusive kernel-level root cause."

### 9. Kubernetes v1.36: PSI Metrics for Kubernetes Graduates to GA
- Publisher: kubernetes.io blog, 2026-05-12 (Maria Fernanda Romano Silva, Google Cloud)
- URL: https://kubernetes.io/blog/2026/05/12/kubernetes-v1-36-psi-metrics-ga/
- READ
- What it says:
  - GA in v1.36; no feature gate needed. The kubelet now checks the kernel actually supports PSI (no fake zeros when booted with `psi=0`).
  - Exposed at node, pod and container level via `/metrics/cadvisor` and the Summary API.
  - Measured overhead: kubelet about 0.1 core; kernel 0.037-0.125 core.
  - No mention of autoscaling, scheduling or eviction.
- Gap: Pressure no longer needs its own PSI reader on modern clusters, because the kubelet provides PSI. The new part has to be the *control loop* (HPA and Score), and maybe the agent's sub-second avg10 or trigger data.

### 10. Kubernetes v1.34: PSI Metrics for Kubernetes Graduates to Beta
- Publisher: kubernetes.io blog, 2025-09-04
- URL: https://kubernetes.io/blog/2025/09/04/kubernetes-v1-34-introducing-psi-metrics-beta/
- PARTIAL (search snippets)
- What it says: Beta in 1.34. Lists "use PSI metrics to trigger autoscaling events" as a *use case*, but ships no implementation.
- Gap: The upstream post names PSI autoscaling as an idea. Pressure can't claim the idea, only a working, measured implementation.

### 11. KEP-4205: Expose PSI Metrics
- Publisher: kubernetes.dev, implemented 2026-04-29
- URL: https://www.kubernetes.dev/resources/keps/4205/
- READ
- What it says:
  - Alpha 1.33, beta 1.34, GA 1.36; gate `KubeletPSI`.
  - Exposes the six `container_pressure_*_seconds_total` metrics.
  - Using PSI for eviction or OOM is a non-goal. Phase 2 was split out on 2025-06-10.
- Gap: It confirms upstream exposes PSI but doesn't act on it. Pressure's "act on PSI" angle is still open.

### 12. KEP-5394: PSI based Node Conditions
- Publisher: kubernetes.dev, alpha in v1.36
- URL: https://www.kubernetes.dev/resources/keps/5394/
- READ
- What it says:
  - Gate `PSINodeCondition`. Adds memory and disk contention-pressure node conditions, turned into `NoSchedule` taints.
  - A CPU taint is designed, but no CPU condition ships in alpha (CPU is compressible). The threshold default is not set yet; it uses avg60 with avg10 for trend.
  - Filter, not score.
- Gap: **It partly shrinks Pressure's scheduler gap.** Upstream will steer pods away from pressured nodes, but only as a binary filter, without CPU, and without looking at each pod. A graded CPU-PSI *Score* is still new. Cite this KEP and position the Score plugin as complementary.

### 13. Beyond CPU Utilization: Using PSI to Diagnose Kubernetes Resource Contention
- Publisher: kubernetes.io blog, 2026-12-01 (Nitin Ware)
- URL: https://kubernetes.io/blog/2026/12/01/using-psi-to-diagnose-kubernetes-resource-contention/
- READ
- What it says:
  - kind v1.36.1 experiment. Two runs show the same 2001m CPU but 0.33% vs 99.63% CPU pressure. A 500m-limited pod shows 75% pressure with spare node CPU, caused by CFS throttling.
  - Uses `container_pressure_cpu_waiting_seconds_total` and `container_cpu_cfs_throttled_periods_total`.
  - Advice: compare PSI against your own baseline and against latency and traces.
  - No HPA or Score.
- Gap: It validates Pressure's premise publicly (a reviewer could say "just read this blog"). The method is manual diagnosis. Lantern+Pressure automates both the join with traces and the scaling action. The kind experiment is a good benchmark to reproduce.

### 14. Load-aware rebalancing with OpenShift Virtualization (descheduler + PSI)
- Publisher: Red Hat Developer, 2024-12-19 (updated 2025-01-06)
- URL: https://developers.redhat.com/blog/2024/12/19/load-aware-rebalancing-openshift-virtualization
- READ
- What it says:
  - Extends the descheduler's LongLifecycle profile to use node PSI (`rate(node_pressure_cpu_waiting_seconds_total[1m])`) from node-exporter.
  - Evicts pods and adds `PreferNoSchedule` taints to overused nodes.
  - Upstream PR kubernetes-sigs/descheduler #1555. Developer Preview.
  - Explicitly rejected a scheduler plugin.
- Gap: Prior art for PSI-driven *placement*, but it works on nodes, uses eviction and taints, and targets VMs. Pressure's Score plugin plus PSI per pod for HPA is still different. Cite it and contrast with it.

### 15. Prepare to enable Linux pressure stall information on Red Hat OpenShift
- Publisher: Red Hat Developer, 2026-03-18
- URL: https://developers.redhat.com/articles/2026/03/18/prepare-enable-linux-pressure-stall-information-red-hat-openshift
- UNVERIFIED (snippet)
- What it says: Enabling PSI shows no observable kubelet overhead, but Prometheus memory grows with the number of containers.
- Gap: Overhead context only. It doesn't change the gap.

### 16. AI-powered Root Cause Analysis (Coroot)
- Publisher: Coroot blog, 2025-05-06 (Nikolay Sivko)
- URL: https://coroot.com/blog/we-built-ai-powered-root-cause-analysis-that-actually-works/
- READ
- What it says:
  - Starts from the affected service and walks its dependency graph. Machine learning ranks likely causes using eBPF metrics, logs, traces and profiles. An LLM then summarizes.
  - Works per service, not per span. Doesn't name retransmits, DNS, throttling or run queue specifically. Enterprise-only.
- Gap: An automated root cause product built on eBPF exists. Lantern must stress per-span, explainable rules with named kernel evidence, and open source. A Coroot comparison should be in the README.

### 17. eBPF network metrics: kernel network view for APM and infra (New Relic)
- Publisher: New Relic blog, 2026-02-24 (preview)
- URL: https://newrelic.com/blog/infrastructure-monitoring/ebpf-network-metrics-kernel-network-view-apm-infra
- READ
- What it says:
  - eBPF metrics for TCP handshake latency, retransmits, abnormal closes, DNS failures and socket errors, linked to the originating process.
  - Shown as a "Network View" tab per APM entity, so it is linked per entity, not per request.
  - No automatic root cause ("confirm (or rule out)").
- Gap: A big vendor now puts kernel network evidence beside APM, which shrinks the "nobody shows it" pitch. Per-request join plus a verdict is still open.

### 18. Datadog: APM + Cloud Network Monitoring debugging
- Publisher: Datadog blog / docs, 2020 blog; docs current
- URL: https://datadoghq.com/blog/apm-cnm-application-debugging (docs: https://docs.datadoghq.com/network_monitoring/cloud_network_monitoring/guide/detecting_application_availability/)
- UNVERIFIED (search snippets only)
- What it says: APM has a Network tab with retransmits and RTT per service. The docs' manual rule: steady network RTT with high app duration means the app; high RTT with normal duration means the network.
- Gap: Datadog documents a *manual* version of Lantern's app-vs-network rule. Lantern turns it into code per span and adds DNS, conntrack and CPU.

### 19. Isovalent Enterprise for Tetragon: Deeper Host Network Observability
- Publisher: Isovalent blog, around 2024-2025
- URL: https://isovalent.com/blog/post/tetragon-network-observability-dashboards
- UNVERIFIED (snippets, including a Splunk secondary source)
- What it says: Tetragon dashboards for TCP and UDP latency, RTT for each flow, retransmits and resets. Enterprise only.
- Gap: More network-only evidence with no span join. Small shrink.

### 20. Boosting speed: use eBPF and netstacklat to troubleshoot latency
- Publisher: Red Hat Developer, 2026-04-29 (Høiland-Jørgensen, Ferlin-Reiter, Sundberg)
- URL: https://developers.redhat.com/articles/2026/04/29/boosting-speed-use-ebpf-and-netstacklat-troubleshoot-latency
- READ
- What it says:
  - Measures how long received packets wait in the kernel stack at seven hook points (ip-start to tcp-socket-read). Base-2 histograms; exports to Prometheus via ebpf_exporter.
  - Host-level only. No Kubernetes, no request or trace link.
- Gap: Doesn't shrink the gap. It is a good extra evidence source ("kernel receive queue" layer) and a citable kernel method.

### 21. GKE Dataplane V2 observability (docs) and Managed Hubble blog
- Publisher: Google Cloud docs; blog 2024-12-16
- URL: https://docs.cloud.google.com/kubernetes-engine/docs/concepts/about-dpv2-observability ; https://cloud.google.com/blog/products/containers-kubernetes/using-hubble-for-gke-dataplane-v2-observability
- PARTIAL (snippets)
- What it says: Flow metrics, policy verdicts and topology. Not latency per flow. No Cloud Trace link found.
- Gap: Google's managed offering doesn't join network data to traces. Lantern's gap on GKE remains.

### 22. GKE: Autoscale Pods using custom or external metrics (AutoscalingMetric)
- Publisher: Google Cloud docs, around Aug 2026
- URL: https://docs.cloud.google.com/kubernetes-engine/docs/how-to/autoscale-using-metrics
- READ
- What it says:
  - The `AutoscalingMetric` CRD (`autoscaling.gke.io/v1beta1`) feeds a managed adapter. Custom Pod metrics (GKE 1.37) must be gauges served by the workload's own pods.
  - PromQL via Cloud Monitoring.
  - No PSI mention.
- Gap: Lowers the cost of building a PSI HPA on GKE (PromQL over `container_pressure_*`). Nobody has shipped PSI scaling here, so it's still open, but the "adapter" part is now commodity. Focus Pressure on the *policy*.

### 23. Trimaran: load-aware scheduling plugins (scheduler-plugins)
- Publisher: kubernetes-sigs README / Red Hat blog, ongoing
- URL: https://github.com/kubernetes-sigs/scheduler-plugins/blob/master/pkg/trimaran/README.md
- PARTIAL (snippets)
- What it says: TargetLoadPacking and LoadVariationRiskBalancing (mean + std of utilization) are fed by load-watcher (metrics-server, Prometheus, SignalFx). Scores on utilization, not pressure.
- Gap: The Score-plugin pattern exists, but on utilization. A PSI Score is a direct, explainable extension. Compare against LoadVariationRiskBalancing as the baseline.

### 24. Koordetector / C-Koordinator
- Publisher: koordinator-sh GitHub; arXiv 2507.18005 (Jul 2025)
- URL: https://github.com/koordinator-sh/koordetector ; https://arxiv.org/html/2507.18005v1
- UNVERIFIED (snippets)
- What it says: Koordinator's detector treats PSI as a node-level interference metric with a common threshold. C-Koordinator (Alibaba) predicts interference from CPI.
- Gap: **Could shrink Pressure's gap.** Koordinator may already use PSI for interference-aware management. Read koordlet's PSI handling before claiming "first PSI-aware scheduler."

### 25. MicroLens: performance analysis for microservices using hidden metrics with BPF
- Publisher: IBM Research / KubeCon NA 2025
- URL: https://www.research.ibm.com/publications/microlens-a-performance-analysis-framework-for-microservices-using-hidden-metrics-with-bpf
- UNVERIFIED (title and snippet)
- What it says: Uses hidden BPF kernel metrics to find the root cause of performance regressions.
- Gap: Possibly close to Lantern (kernel metrics leading to a root cause). Read it before the novelty claim.

## Not found (searched, nothing came up)
- A KEDA scaler or GitHub project that scales on PSI.
- A kube-scheduler Score plugin that uses PSI.
- A KubeCon 2025/2026 talk on PSI autoscaling. The schedule wasn't indexed, so this is not a proof of absence.
- A Google Cloud blog post on PSI in GKE.
- Any product or paper that attaches *CPU run-queue or CFS throttling* evidence to individual OTel spans and names a layer.

## Verdict
1. **About 60% of Lantern's original gap remains.** DeepFlow (2023) already joins eBPF network data such as retransmits to traces on Kubernetes. OBI v1.0 and New Relic (2026) made kernel TCP and DNS signals a standard feature. "Kernel network evidence beside traces" is no longer novel.
2. **What is left for Lantern:** an automatic, explainable *verdict for each slow span* (app / runtime / CPU / TCP / DNS / network), built as an OTel tail-sampling collector processor. It should include *CPU run-queue and CFS throttling*, which DeepFlow, OBI, New Relic and Datadog all leave out. It should also be scored against injected faults (a confusion matrix), which none of them publish.
3. **About 70% of Pressure's gap remains.** PSI is GA (v1.36) and upstream calls autoscaling a use case. KEP-5394 adds PSI taints (memory and disk only in alpha, filter only), and Red Hat's descheduler uses node PSI. Nobody ships a PSI HPA or a CPU-PSI *Score* plugin. Koordinator and NRCAC are unread risks, so check both before claiming "first."
4. **Sharpest framing:** "DeepFlow shows you the network next to the trace; Lantern tells you, for each slow span, which layer did it, CPU scheduling included, and proves it with a fault-injection confusion matrix. Pressure then acts on the same kernel signal (PSI) that upstream Kubernetes exposes but deliberately doesn't use."
5. **Must-do before writing the README:**
   - read NRCAC (INFOCOM 2025), MicroLens (KubeCon 2025) and Koordinator's PSI handling;
   - cite DeepFlow, OBI, KEP-5394 and the Red Hat descheduler as prior art;
   - build on OBI or SDK spans rather than writing a new tracer.
