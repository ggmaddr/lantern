#!/usr/bin/env bash
# Smoke test: run the built collector with config/local.yaml, send one slow
# span over OTLP/HTTP and check it comes out with lantern.verdict=unknown.
# Needs: make go-collector first. Used by: make go-collector-smoke.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
bin="$here/_build/otelcol-lantern"
log="$(mktemp)"
trap 'kill "${pid:-}" 2>/dev/null || true; rm -f "$log"' EXIT

[[ -x "$bin" ]] || { echo "missing $bin: run make go-collector" >&2; exit 1; }

"$bin" --config "$here/config/local.yaml" >"$log" 2>&1 &
pid=$!

for _ in $(seq 1 50); do
  grep -q "Everything is ready" "$log" && break
  kill -0 "$pid" 2>/dev/null || { cat "$log" >&2; exit 1; }
  sleep 0.2
done

now_s=$(date +%s)
start="$(( now_s - 1 ))000000000"
end="$(( now_s - 1 ))500000000"

curl -fsS -X POST http://127.0.0.1:4318/v1/traces \
  -H 'Content-Type: application/json' \
  -d @- <<JSON
{"resourceSpans":[{"resource":{"attributes":[
  {"key":"service.name","value":{"stringValue":"smoke"}},
  {"key":"k8s.node.name","value":{"stringValue":"smoke-node"}},
  {"key":"k8s.pod.uid","value":{"stringValue":"smoke-pod"}}]},
 "scopeSpans":[{"spans":[{
  "traceId":"5b8efff798038103d269b633813fc60c",
  "spanId":"eee19b7ec3c1b174",
  "name":"GET /slow","kind":2,
  "startTimeUnixNano":"$start","endTimeUnixNano":"$end"}]}]}]}
JSON
echo

for _ in $(seq 1 50); do
  grep -q "lantern.verdict: Str(unknown)" "$log" && break
  sleep 0.2
done

if grep -q "lantern.verdict: Str(unknown)" "$log"; then
  grep -E "lantern\.(verdict|agent_outcome|agent_query_ms)" "$log"
  echo "PASS: span passed through with lantern.verdict=unknown"
else
  cat "$log" >&2
  echo "FAIL: no lantern.verdict=unknown in collector output" >&2
  exit 1
fi
