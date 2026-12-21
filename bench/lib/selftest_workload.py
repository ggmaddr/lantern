#!/usr/bin/env python3
"""Tiny real workload for the pipeline self-test (experiment e0).

Times `count` spawns of /usr/bin/true (closed loop, on purpose: this tests the
pipeline, not a load generator) and writes one base64 HdrHistogram in
microseconds to OUT. Its numbers describe process-spawn latency on this host
and nothing about Lantern.

Usage: selftest_workload.py OUT [--count 200]
"""
import argparse
import subprocess
import time

from hdrh.histogram import HdrHistogram


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("out")
    ap.add_argument("--count", type=int, default=200)
    a = ap.parse_args()
    h = HdrHistogram(1, 60_000_000, 3)
    for _ in range(a.count):
        t0 = time.perf_counter_ns()
        subprocess.run(["/usr/bin/true"], check=True)
        h.record_value(max(1, (time.perf_counter_ns() - t0) // 1000))
    with open(a.out, "w") as f:
        f.write(h.encode().decode() + "\n")


if __name__ == "__main__":
    main()
