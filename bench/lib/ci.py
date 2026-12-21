#!/usr/bin/env python3
"""Bootstrap confidence interval for a statistic over per-run values.

Usage:
  ci.py --stat mean --unit ms values.json
  ci.py --stat proportion runs.txt          (values are 0/1, e.g. verdict correct)
  ci.py --stat p99 --level 0.95 --resamples 10000 --seed 1 values.txt

Input: a JSON array of numbers, or one number per line.
Output: the `estimate` shape in bench/schema/result.schema.json:
  {value, unit, n, ci: {low, high, level, method, statistic, resamples, seed}}

Method: percentile bootstrap. Resample the n values with replacement
`resamples` times, compute the statistic each time, take the
(1-level)/2 and (1+level)/2 quantiles. The seed is recorded so the interval
is reproducible.

Use it on per-run values (one value per independent run), not per-request
values: requests inside one run are not independent.
Stdlib only.
"""
import argparse
import json
import math
import random
import statistics
import sys


def quantile(sorted_vals, q):
    """Linear interpolation between closest ranks (numpy's default)."""
    if not sorted_vals:
        raise ValueError("empty")
    pos = (len(sorted_vals) - 1) * q
    lo, hi = math.floor(pos), math.ceil(pos)
    if lo == hi:
        return sorted_vals[lo]
    return sorted_vals[lo] + (sorted_vals[hi] - sorted_vals[lo]) * (pos - lo)


def stat_fn(name):
    if name in ("mean", "proportion"):
        return statistics.fmean
    if name == "median":
        return statistics.median
    if name.startswith("p"):
        q = float(name[1:].replace("_", ".")) / 100.0
        if not 0 < q < 1:
            sys.exit("ci.py: percentile out of range: " + name)
        return lambda xs: quantile(sorted(xs), q)
    sys.exit("ci.py: unknown statistic " + name)


def load(path):
    with open(path) as f:
        text = f.read().strip()
    if text.startswith("["):
        vals = json.loads(text)
    else:
        vals = [line for line in text.splitlines() if line.strip()]
    return [float(v) for v in vals]


def bootstrap(values, stat, level, resamples, seed):
    rng = random.Random(seed)
    n = len(values)
    f = stat_fn(stat)
    boots = sorted(f([values[rng.randrange(n)] for _ in range(n)]) for _ in range(resamples))
    return quantile(boots, (1 - level) / 2), quantile(boots, (1 + level) / 2)


def estimate(values, stat="mean", unit="", level=0.95, resamples=10000, seed=1):
    if stat == "proportion" and any(v not in (0.0, 1.0) for v in values):
        sys.exit("ci.py: --stat proportion wants only 0/1 values")
    out = {"value": stat_fn(stat)(values), "unit": unit, "n": len(values)}
    if len(values) < 2:
        out["ci"] = None
        out["ci_note"] = "n < 2: no interval"
        return out
    low, high = bootstrap(values, stat, level, resamples, seed)
    out["ci"] = {
        "low": low, "high": high, "level": level,
        "method": "percentile bootstrap", "statistic": stat,
        "resamples": resamples, "seed": seed,
    }
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("file")
    ap.add_argument("--stat", default="mean", help="mean, median, proportion, p50, p99, p99_9 ...")
    ap.add_argument("--unit", default="")
    ap.add_argument("--level", type=float, default=0.95)
    ap.add_argument("--resamples", type=int, default=10000)
    ap.add_argument("--seed", type=int, default=1)
    a = ap.parse_args()
    vals = load(a.file)
    if not vals:
        sys.exit("ci.py: no values in " + a.file)
    print(json.dumps(estimate(vals, a.stat, a.unit, a.level, a.resamples, a.seed), indent=2))


if __name__ == "__main__":
    main()
