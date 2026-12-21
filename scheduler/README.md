# scheduler/

Go kube-scheduler Score plugin, run as a second scheduler (`lantern-scheduler`).

- **Owner:** WS-E (plugin registration, build, scheduler config, kind manifests).
- **Grady's core (`TODO(grady)`):** `pkg/pressurescore/score.go`, the body of `Score`. The stub returns 50 for every node.
- **Make targets:** `mk/go.mk` only.

## How it works

- `cmd/lantern-scheduler/main.go`: `kube-scheduler` with `LanternPressure` compiled in through `app.WithPlugin`.
  - This is the same out-of-tree pattern as `kubernetes-sigs/scheduler-plugins` `cmd/scheduler`; that repo's own plugins are not imported.
  - Pinned to `k8s.io/kubernetes` v1.36.8, the version `scheduler-plugins` v0.36.8 builds against. The `replace` block in `go.mod` points the staging modules at v0.36.8.
- `pkg/lanternpressure/`: the plugin.
  - A poller lists agent pods from the scheduler's own pod informer and scrapes `lantern_node_cpu_pressure_some_avg10` every `scrapeInterval`.
  - `Score` builds a `pressurescore.Input` (node PSI, its age, latency-critical pods on the node, whether this pod is latency-critical) and clamps the result to 0–100.
  - A failed scrape keeps the last value; `PSIAge` tells `Score` how old it is.
  - It does not implement `SignPlugin`, so opportunistic batching is off for this profile (scores depend on live PSI).
- `pkg/agentmetrics/`: Prometheus text scrape and parse.
- `config/scheduler-config.yaml`: the second profile, `schedulerName: lantern-scheduler`, default plugins plus `LanternPressure`. Weight left at the default until M7.
- `deploy/kind/`: ServiceAccount, RBAC, ConfigMap and Deployment in `kube-system`, plus a test pod.

## Run it in kind (after M0)

```bash
make go-scheduler-kind GO_KIND_CLUSTER=lantern
```

- Builds the image, loads it into kind, deploys it, applies `deploy/kind/test-pod.yaml` and waits for `PodScheduled`.
- Opt a pod in with `schedulerName: lantern-scheduler`. Mark it latency-critical with the label `lantern.io/latency-critical: "true"`.

## Commands

```bash
make go-test
```

```bash
make go-test-grady
```
