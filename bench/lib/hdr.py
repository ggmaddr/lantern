#!/usr/bin/env python3
"""Merge HdrHistogram files and print a latency summary as JSON.

Usage:
  hdr.py merge --unit us run1.hlog run2.hlog ... [--out merged.hist]

Input files may be either:
  - an HdrHistogram interval log (the standard .hlog format: '#' comment lines,
    a '"StartTimestamp",...' header, then CSV lines whose last field is a
    base64 compressed histogram), or
  - one base64 compressed histogram per line (what hdrhistogram-go's
    Encode() and the Python hdrh encode() produce).

Every histogram in every file is added into one histogram, so percentiles are
over all recorded requests, never an average of per-run percentiles.

--unit is the unit the load generator recorded values in. This script never
rescales; it only labels. The output is the `latency` shape in
bench/schema/result.schema.json.

Needs the bench venv (make bench-deps) for the `hdrhistogram` package.
"""
import argparse
import hashlib
import json
import sys

try:
    from hdrh.histogram import HdrHistogram
except ImportError:
    sys.exit("hdr.py: package 'hdrhistogram' missing. Run: make bench-deps")

PERCENTILES = {"p50": 50.0, "p90": 90.0, "p99": 99.0, "p999": 99.9, "p9999": 99.99}


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def blobs(path):
    with open(path) as f:
        for raw in f:
            line = raw.strip()
            if not line or line.startswith("#") or line.startswith('"'):
                continue
            yield line.rsplit(",", 1)[-1]


def merge(paths):
    merged = None
    histograms = 0
    for path in paths:
        for blob in blobs(path):
            h = HdrHistogram.decode(blob.encode())
            histograms += 1
            if merged is None:
                merged = h
            else:
                merged.add(h)
    if merged is None:
        sys.exit("hdr.py: no histograms found in " + ", ".join(paths))
    return merged, histograms


def summary(h, unit, paths, histograms):
    out = {
        "unit": unit,
        "count": h.get_total_count(),
        "min": h.get_min_value(),
        "mean": round(h.get_mean_value(), 3),
        "max": h.get_max_value(),
    }
    for name, p in PERCENTILES.items():
        out[name] = h.get_value_at_percentile(p)
    out["source"] = {
        "tool": "HdrHistogram (python hdrh), merged",
        "histograms_merged": histograms,
        "significant_figures": h.significant_figures,
        "files": [{"path": p, "sha256": sha256(p)} for p in paths],
    }
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    m = sub.add_parser("merge", help="merge histogram files, print summary JSON")
    m.add_argument("files", nargs="+")
    m.add_argument("--unit", required=True, choices=["ns", "us", "ms"],
                   help="unit the values were recorded in")
    m.add_argument("--out", help="also write the merged histogram (base64) here")
    args = ap.parse_args()

    h, n = merge(args.files)
    if args.out:
        with open(args.out, "w") as f:
            f.write(h.encode().decode() + "\n")
    print(json.dumps(summary(h, args.unit, args.files, n), indent=2))


if __name__ == "__main__":
    main()
