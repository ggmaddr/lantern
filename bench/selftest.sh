#!/usr/bin/env bash
# e0: pipeline self-test. Runs a tiny real workload, merges its HdrHistograms,
# bootstraps a confidence interval, writes a result file and validates it,
# then checks that the schema rejects broken files.
#
# Output goes to bench/.selftest/ (git-ignored), never to bench/results/:
# these numbers are about process spawns on this host, not about Lantern.
source "$(dirname "$0")/lib/common.sh"

RUNS="${RUNS:-5}"
COUNT="${COUNT:-200}"
OUT_ROOT="$BENCH_DIR/.selftest"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

bench_log "e0 self-test: $RUNS runs x $COUNT spawns of /usr/bin/true"
bench_python "$BENCH_DIR/lib/hwinfo.py" --text >&2

start=$(date +%s)
for i in $(seq 1 "$RUNS"); do
  bench_python "$BENCH_DIR/lib/selftest_workload.py" "$WORK/run$i.hist" --count "$COUNT"
  bench_python "$BENCH_DIR/lib/hdr.py" merge --unit us "$WORK/run$i.hist" \
    | bench_python -c 'import json,sys; print(json.load(sys.stdin)["p99"])' >> "$WORK/p99_per_run.txt"
done
end=$(date +%s)

bench_python "$BENCH_DIR/lib/hdr.py" merge --unit us "$WORK"/run*.hist > "$WORK/latency.json"
bench_python "$BENCH_DIR/lib/ci.py" --stat median --unit us "$WORK/p99_per_run.txt" > "$WORK/p99_ci.json"

bench_python - "$WORK" <<'PY'
import json, os, sys
w = sys.argv[1]
lat = json.load(open(os.path.join(w, "latency.json")))
ci = json.load(open(os.path.join(w, "p99_ci.json")))
json.dump({"spawn_latency": lat, "spawn_p99_per_run_median": ci},
          open(os.path.join(w, "metrics.json"), "w"), indent=2)
json.dump({"open_loop": False, "tool": "bench/lib/selftest_workload.py"},
          open(os.path.join(w, "load.json"), "w"))
PY

path=$(bench_write_result \
  --experiment e0 \
  --title "Pipeline self-test (process spawn latency, not a Lantern result)" \
  --n "$RUNS" \
  --metrics "$WORK/metrics.json" \
  --load "$WORK/load.json" \
  --input "$WORK/run1.hist" \
  --duration-s "$((end - start))" \
  --limit "Self-test of the bench pipeline only; says nothing about Lantern" \
  --limit "Closed loop on purpose; real experiments use the open-loop load generator" \
  --limit "Not pinned to cores" \
  --command "make bench-selftest" \
  --out-root "$OUT_ROOT" \
  --force)
bench_log "wrote $path"

bench_python "$BENCH_DIR/lib/result.py" validate "$path"

bench_log "negative checks: each broken copy must be rejected"
bench_python - "$path" "$WORK" <<'PY'
import copy, json, os, sys
src, w = sys.argv[1], sys.argv[2]
doc = json.load(open(src))
cases = {
    "no_hardware": lambda d: d.pop("hardware"),
    "no_kernel": lambda d: d.pop("kernel"),
    "no_n": lambda d: d.pop("n"),
    "placeholder_metric": lambda d: d["metrics"].update(p99="[X]"),
    "estimate_without_n": lambda d: d["metrics"]["spawn_p99_per_run_median"].pop("n"),
    "latency_without_source": lambda d: d["metrics"]["spawn_latency"].pop("source"),
    "bad_experiment": lambda d: d.update(experiment="e99"),
}
for name, f in cases.items():
    d = copy.deepcopy(doc)
    f(d)
    json.dump(d, open(os.path.join(w, f"bad_{name}.json"), "w"))
PY
failed=0
for bad in "$WORK"/bad_*.json; do
  if bench_python "$BENCH_DIR/lib/result.py" validate "$bad" >/dev/null; then
    bench_log "FAIL: schema accepted $(basename "$bad")"
    failed=1
  else
    bench_log "ok: schema rejected $(basename "$bad")"
  fi
done
[[ $failed == 0 ]] || bench_die "schema accepted a broken file"
bench_log "self-test passed"
