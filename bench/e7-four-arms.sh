#!/usr/bin/env bash
# e7: stub until M7 writes the body (DESIGN.md section 11).
# Fails with exit code 2 and names the first missing input.
source "$(dirname "$0")/lib/common.sh"

bench_need_linux
bench_need_path harness/loadgen "WS-A harness (open-loop load generator)"
bench_need_path harness/faults "WS-A harness (fault injector)"
bench_need_path agent/lantern-agent "WS-D agent scaffold and M3 probes"
bench_need_path adapter "WS-E adapter scaffold and M6 signal"
bench_need_path scheduler "WS-E scheduler scaffold and M7 score"
bench_stub e7 "M7" "run CPU-% HPA, PSI HPA, PSI placement and both under the noisy neighbour, [X] runs per arm"
