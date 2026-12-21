# agent/

Rust workspace (aya) for the node agent. Runs on every node as a DaemonSet.

- **Owner:** WS-D writes the scaffold, build and plumbing.
- **Grady's core (`TODO(grady)`, agents never write the bodies):**
  - every program in `lantern-ebpf/` (kernel side);
  - `lantern-agent/src/matching.rs` (events to pod, connection, thread);
  - `lantern-agent/src/psi.rs` (the PSI signal).
- **Shared structs:** `lantern-common/` (WS-D writes, Grady reviews).
- **Make targets:** `mk/agent.mk` only.
- **Contract:** event and evidence JSON shapes are in `DESIGN.md` section 6.
