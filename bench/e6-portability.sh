#!/usr/bin/env bash
# e6: stub until M5 writes the body (DESIGN.md section 11).
# Fails with exit code 2 and names the first missing input.
source "$(dirname "$0")/lib/common.sh"

bench_need_linux
bench_need_path agent/lantern-agent "WS-D agent scaffold and M3 probes"
bench_need_path infra/terraform "WS-B Terraform"
bench_need_path deploy/helm/lantern "WS-B Helm chart"
bench_stub e6 "M5" "load the probes on kind, GKE and EKS node kernels and record pass/fail and kernel versions"
