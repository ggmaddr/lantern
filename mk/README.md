# mk/

One Makefile fragment per workstream. The root `Makefile` only does `include` of every `mk/*.mk` and adds `help`.

- **Owner:** each workstream owns its own file and nothing else:
  - `devbox.mk`: M0
  - `harness.mk`: WS-A
  - `infra.mk`: WS-B
  - `demo.mk`: WS-C
  - `agent.mk`: WS-D
  - `go.mk`: WS-E
  - `bench.mk`: WS-F
- **For `make help` to list a target,** write its description after `##` on the target line:
  - `kind-up: ## Create the local kind cluster`
- Prefix target names with the workstream's area (`devbox-`, `kind-`, `bench-`, ...) so names never clash.
