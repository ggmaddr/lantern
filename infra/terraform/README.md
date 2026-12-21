# infra/terraform

Two small, short-lived clusters for portability checks (M5) and one Pressure run (M7). Owner: WS-B.

## What each module makes

- **`gke/`**
  - Its own VPC and subnet (pods and services in secondary ranges), so destroy leaves nothing behind.
  - A zonal Standard cluster on the `RAPID` release channel, default node pool removed.
  - One x86 node pool: `e2-standard-4`, `COS_CONTAINERD` image, `cgroup_mode = CGROUP_MODE_V2`, 2 nodes by default (1 to 4 allowed).
  - `LEGACY_DATAPATH` by default, so kube-proxy and iptables conntrack stay (the `conntrack` fault needs them). `ADVANCED_DATAPATH` (Dataplane V2, Cilium eBPF) is a variable if we want to test next to another eBPF user.
- **`eks/`**
  - VPC from `terraform-aws-modules/vpc` (2 AZs, one NAT gateway).
  - Cluster from `terraform-aws-modules/eks` v20, with `coredns`, `kube-proxy`, `vpc-cni` add-ons.
  - One managed x86 node group: `m6i.xlarge`, `AL2023_x86_64_STANDARD` (cgroup v2), 2 nodes by default (1 to 4 allowed).
  - `kubernetes_version` has no default: pick one `aws eks describe-cluster-versions` lists on the day.
- **Both**
  - Every resource carries `project=lantern`, `owner`, and `expires-on=<date>` (labels on GCP, tags on AWS). Anything still running after that date is a leak.
  - Output a `kubeconfig` (sensitive) that uses `gke-gcloud-auth-plugin` or `aws eks get-token`.
  - Local state only. State, plans, tfvars and kubeconfigs are gitignored.

## Cost

- GKE per hour: `[X]` (not checked; read the GKE and Compute Engine pricing pages on the day of the run and paste the link here).
- EKS per hour: `[X]` (not checked; read the EKS, EC2 and NAT gateway pricing pages on the day of the run and paste the link here).

## Commands (run from `lantern/`)

- Lint only, creates nothing:

```bash
make infra-lint
```

- Plan only, creates nothing:

```bash
make infra-plan-gke GCP_PROJECT=my-project
```

```bash
make infra-plan-eks KUBE_VERSION=1.xx
```

- Apply: **only after Grady approves in chat, with the region and node count stated.** It also writes `kubeconfig` and `node-kernel.txt`:

```bash
make infra-up-gke GCP_PROJECT=my-project APPROVED=yes
```

```bash
make infra-up-eks KUBE_VERSION=1.xx APPROVED=yes
```

- Install the chart (stub images unless `HELM_ARGS` overrides them):

```bash
make infra-helm-install-gke
```

- Destroy the same day (the matching target for every apply):

```bash
make infra-destroy-gke GCP_PROJECT=my-project
```

```bash
make infra-destroy-eks KUBE_VERSION=1.xx
```

- Change region or node count with `TF_VAR_region=...` and `TF_VAR_node_count=...` in the environment.

## Node kernel record (for E6)

- `make infra-kernel-<cloud>` writes `infra/terraform/<cloud>/node-kernel.txt`: node name, OS image, kernel, kubelet, arch, runtime, and the UTC time read.
- `infra-up-<cloud>` runs it right after apply. Commit that file; it is the only record of which kernel the probes met.

## Checked so far (2026-12-20, on the Mac, no cloud resources made)

- `terraform fmt -check`, `terraform validate` (Terraform 1.17.3; google provider 7.46.2; aws provider 5.100.0, eks module 20.37.2, vpc module 5.21.0): pass.
- `tflint` with the bundled `terraform` recommended preset: pass.
- No cloud-specific tflint ruleset yet (`google`, `aws` plugins): add them with pinned versions when we first apply.
