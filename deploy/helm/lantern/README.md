# Lantern Helm chart

One chart for kind, GKE and EKS. Owner: WS-B. Each component can be turned off with `<component>.enabled=false`.

## Components

- **`agent`: DaemonSet, one per node.**
  - Root inside the container but not privileged: drops all capabilities, adds only `BPF`, `PERFMON`, `SYS_RESOURCE` (more through `agent.extraCapabilities`).
  - Mounts, all read-only: host `/sys/fs/cgroup` at `/host/sys/fs/cgroup` (PSI and `cpu.stat`), `/sys/kernel/btf`, `/sys/kernel/tracing` (tracepoint ids for perf attach), host `/proc` at `/host/proc` (pid to cgroup).
  - `hostNetwork` and `hostPID` stay off. Tracepoints are global, so the agent sees every pod's events without them.
  - Headless Service `<release>-lantern-agent` on port 9464: the gateway and adapter find the agent on a node through its EndpointSlices.
  - RBAC: `get/list/watch pods`, `get nodes`. Nothing else.
  - Not yet checked: whether the runtime's default seccomp profile allows `bpf()` with `CAP_BPF` and no `CAP_SYS_ADMIN`. If it doesn't, M2 sets `agent.seccompProfile.type=Unconfined` and writes down why.
- **`gateway`: OTel collector Deployment.**
  - Pipeline: `otlp → k8sattributes → tail_sampling → lantern processor → otlp exporter`.
  - Tail sampling: `decision_wait`, latency threshold and baseline percent are values (`gateway.tailSampling`).
  - RBAC: what `k8sattributes` needs (pods, namespaces, nodes, replicasets read) plus EndpointSlices in its own namespace to find agents.
  - `gateway.config` replaces the whole collector config if set.
- **`adapter`: custom metrics API server.**
  - Registers `v1beta2` and `v1beta1` of `custom.metrics.k8s.io` as APIServices pointing at its Service.
  - RBAC: `system:auth-delegator`, `extension-apiserver-authentication-reader` in `kube-system`, read on pods, namespaces, EndpointSlices; and a ClusterRole that lets the HPA controller (`kube-system/horizontal-pod-autoscaler`) read custom metrics.
  - TLS: `insecureSkipTLSVerify: true` by default (self-signed cert in `/tmp/certs`), as most metrics adapters ship. Set `adapter.apiService.caBundle` to turn it off.
- **`scheduler`: second scheduler.**
  - Its own `KubeSchedulerConfiguration` in a ConfigMap: one profile `lantern-scheduler`, the score plugin enabled with a weight.
  - Only pods with `schedulerName: lantern-scheduler` use it; the default scheduler is untouched.
  - RBAC: `system:kube-scheduler`, `system:volume-scheduler`, the auth reader role, and a Lease only for its own name in its own namespace.

## Names other workstreams must match

- These are guesses in `values.yaml` until WS-D and WS-E settle them:
  - agent env: `LANTERN_LISTEN_ADDR`, `LANTERN_CGROUP_ROOT`, `LANTERN_PROC_ROOT`, `RUST_LOG`; health at `GET /healthz`; metrics at `/metrics`;
  - collector processor type: `gateway.lanternProcessorType` (default `lantern`), config in `gateway.lanternProcessorConfig`;
  - adapter env: `LANTERN_AGENT_SERVICE`, `LANTERN_AGENT_PORT`; flags `--secure-port`, `--cert-dir`;
  - scheduler score plugin name: `scheduler.scorePluginName` (default `LanternPressure`).
- Images: `global.imageRegistry` is `ghcr.io/REPLACE_ME`; tags default to the chart `appVersion` (`0.0.0-stub`).

## Check it

```bash
make infra-helm-lint infra-helm-template
```

- Checked 2026-12-20: `helm lint` passes; `helm template` renders 32 objects and `kubeconform -strict` finds all 32 valid.
