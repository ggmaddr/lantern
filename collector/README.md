# collector/

Go OpenTelemetry collector distribution (built with OCB) holding the Lantern processor.

- **Owner:** WS-E (OCB manifest, processor factory, config, agent query client).
- **Grady's core (`TODO(grady)`):** `processor/lanternprocessor/verdict/verdict.go`, the body of `Decide`.
- **Make targets:** `mk/go.mk` only.
- **Contract:** span attribute names and the evidence JSON are in `DESIGN.md` section 6. A test reads `DESIGN.md` and fails if the code drifts.

## Layout

- `builder-config.yaml`: OCB manifest.
  - Receivers: `otlp`.
  - Processors: `k8sattributes`, `tail_sampling`, `lantern` (local path), `batch`, `memory_limiter`.
  - Exporters: `loadbalancing`, `otlp`, `otlphttp`, `debug`.
  - Versions: core v1.73.0 / v0.167.0, contrib v0.167.0, `k8sattributes` v1.6.0 (it moved to v1.x).
- `config/`:
  - `loadbalancer.yaml`: first tier. Runs `k8sattributes` (the connection still comes from the app pod there), then routes by trace ID to the gateways.
  - `gateway.yaml`: `otlp → tail_sampling → lantern → batch → otlp`. Agent address and trace store come from env vars.
  - `local.yaml`: no cluster needed; used by the smoke test.
- `processor/lanternprocessor/`: the processor, its own Go module.
  - `factory.go`, `config.go`: component type `lantern`, config and defaults.
  - `processor.go`: picks slow spans, finds their children in the batch, queries agents in parallel (bounded), calls `verdict.Decide`.
  - `attributes.go`: writes `lantern.*` attributes and span events.
  - `agentclient/`: HTTP client for `GET /evidence`, with a timeout on every call.
  - `evidence/`: Go types for the evidence JSON.
  - `verdict/`: Grady's rules (stub returns `unknown`).
- `smoke.sh`: starts the built collector, posts one slow span, checks for `lantern.verdict: Str(unknown)`.

## How a slow span is handled

- A span counts as slow when it lasts at least `slow_threshold`.
- The node comes from the `k8s.node.name` resource attribute and the pod from `k8s.pod.uid`.
  - Either missing: `unknown`, outcome `no_endpoint`, no query.
- Agent URL: `agent_endpoints[node]` if set, else `agent_endpoint` with `{node}` replaced.
- Query window: span start minus `window_padding` to span end plus `window_padding`, in Unix ns.
- Timeout, connection refused, bad status or bad JSON: `lantern.verdict=unknown`, and `lantern.agent_outcome` says which. `Decide` is never called without evidence.
- Each query's time is recorded twice: the `lantern.agent_query_ms` span attribute, and a histogram of the same name with an `outcome` attribute.

## Config (defaults are placeholders, tune in M4)

| Key | Default | Meaning |
|---|---|---|
| `agent_endpoint` | `http://{node}:9464` | agent base URL template |
| `agent_endpoints` | none | node name → fixed base URL |
| `timeout` | 250ms | bound on one agent query |
| `slow_threshold` | 100ms | spans shorter than this are left alone |
| `window_padding` | 50ms | added on both sides for clock skew |
| `max_concurrency` | 16 | agent queries in flight per batch |
| `span_events` | true | one span event per DNS answer and TCP peer |

## Open point for M4

- Inside a cluster, the node name may not resolve to the agent. Options: agent with `hostNetwork` plus a node-IP lookup, or the processor watching agent pods for node → pod IP. The `Resolver` interface in `agentclient/` is where either goes.

## Commands

```bash
make go-build
```

```bash
make go-test
```

```bash
make go-collector-validate
```

```bash
make go-collector-smoke
```

```bash
make go-test-grady
```

- `go-test-grady` runs the failing tests for `Decide` (build tag `grady`). They fail until Grady writes the rules.
