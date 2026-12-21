#!/usr/bin/env bash
# e5: stub until M5 writes the body (DESIGN.md section 11).
# Fails with exit code 2 and names the first missing input.
source "$(dirname "$0")/lib/common.sh"

bench_need_linux
bench_need_path harness/loadgen "WS-A harness (open-loop load generator)"
bench_need_path agent/lantern-agent "WS-D agent scaffold and M3 probes"
bench_need_path collector/processor/lanternprocessor "WS-E collector scaffold and M4 verdict"
bench_stub e5 "M5" "measure p50/p99/p99.9, agent CPU, memory and ring drops for agent off, probes only, sched probes off, full"
