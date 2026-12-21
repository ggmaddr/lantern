# adapter/

Go custom-metrics adapter that serves `pods/lantern_pressure` to the HPA.

- **Owner:** WS-E (adapter shell on `custom-metrics-apiserver`). APIService, RBAC and HPA manifests are M6 work.
- **Grady's core (`TODO(grady)`):** `pkg/signal/signal.go`, the bodies of `Update` and `Forget` and the `Signal` state. The stub returns the raw PSI unchanged.
- **Make targets:** `mk/go.mk` only.

## How it works

- `cmd/lantern-adapter/`: `custom-metrics-apiserver` `AdapterBase` plus Lantern flags.
- `pkg/scrape/`: every `--scrape-interval`:
  - lists running agent pods (`--agent-namespace`, `--agent-selector`);
  - scrapes `http://<pod IP>:<--agent-metrics-port><--agent-metrics-path>` in parallel;
  - reads the per-pod metrics named in `DESIGN.md` section 6 into a `signal.Sample`;
  - calls `signal.Update` from one goroutine, in pod order, and stores the result;
  - drops values older than `--stale-after` and calls `signal.Forget`.
- `pkg/provider/`: serves `lantern_pressure` for pods.
  - Value is a milli-quantity: 12.345 is served as `12345m`.
  - A pod with no fresh value is left out, so the HPA keeps its replica count (`DESIGN.md` section 9).
- Versions: `custom-metrics-apiserver` v1.37.0 with `k8s.io/*` v0.37.0.

## Commands

```bash
make go-test
```

```bash
make go-test-grady
```

- `go-test-grady` runs the failing signal tests (self-throttling must not look like contention; a short spike is damped).
