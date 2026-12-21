#!/usr/bin/env bash
# e9: stub until M6 writes the body (DESIGN.md section 11).
# Fails with exit code 2 and names the first missing input.
source "$(dirname "$0")/lib/common.sh"

bench_need_linux
bench_need_path harness/loadgen "WS-A harness (open-loop load generator)"
bench_need_path harness/faults "WS-A harness (fault injector)"
bench_need_path agent/lantern-agent "WS-D agent scaffold and M3 probes"
bench_stub e9 "M6" "step the contention and time agent PSI against kubelet PSI"
