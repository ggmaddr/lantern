# deploy/

Kubernetes manifests and charts.

- `kind/`: kind cluster configs and local manifests. **Owner:** WS-A.
- `helm/lantern/`: the Helm chart for every cluster (kind, GKE, EKS). **Owner:** WS-B.
- Each owner touches only its own subfolder.
