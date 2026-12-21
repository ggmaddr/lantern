# Lantern: rules for AI agents

Read the parent `../AGENTS.md` first; its rules apply here. The approved idea is `../PROJECT-IDEAS.md` section 3 (Lantern + Pressure), with the demo design in section 5 and the proof standard in section 7.

- **What it is:** a Rust eBPF agent on every Kubernetes node joins kernel evidence (TCP retransmits, DNS delay, conntrack drops, run-queue wait) to slow OpenTelemetry spans and names the layer at fault (Lantern). The same agent reads per-pod PSI, which drives autoscaling and pod placement (Pressure).
- **Languages:** Rust (aya eBPF probes, node agent) + Go (OTel collector processor, HPA metrics adapter, kube-scheduler score plugin, CLI). No C++ here.
- **Grady's core (agents never write these bodies):** the eBPF probes and event-to-connection matching, the attribution rules (the verdict), the PSI scaling logic, the scheduler score. Mark them `TODO(grady)` in skeletons.
- **Agents write:** kind cluster setup, Terraform for GKE and EKS, Helm chart, fault-injection harness, load generator, test apps, dashboards, tests, the demo page (sheets A-01 to A-05).
- **Status and milestones:** `PLAN.md` (written by the planning session). Update it at the end of every session.
