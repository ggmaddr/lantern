# infra/

Terraform for short-lived cloud clusters.

- **Owner:** WS-B.
- `terraform/gke/` and `terraform/eks/`: create, run, destroy the same day.
- Every run ends with `terraform destroy`.
- **Make targets:** `mk/infra.mk` only.
