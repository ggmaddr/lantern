#!/usr/bin/env bash
# e1b: stub until M4 writes the body (DESIGN.md section 11).
# Fails with exit code 2 and names the first missing input.
source "$(dirname "$0")/lib/common.sh"

bench_need_linux
bench_need_path harness/loadgen "WS-A harness (open-loop load generator)"
bench_need_path harness/faults "WS-A harness (fault injector)"
bench_need_path agent/lantern-agent "WS-D agent scaffold and M3 probes"
bench_need_path collector/processor/lanternprocessor "WS-E collector scaffold and M4 verdict"
bench_stub e1b "M4" "run one service on two pods with only one on a contended node, and score per-pod verdicts against per-service correlation"
