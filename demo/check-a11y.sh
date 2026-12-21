#!/usr/bin/env bash
# Lighthouse accessibility check on every sheet. Fails unless each scores 100.
# Needs Node 18+ and Chrome (or CHROME_PATH). Usage: demo/check-a11y.sh [port]
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
port="${1:-8765}"
out="$(mktemp -d)"
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$here" >/dev/null 2>&1 &
server=$!
trap 'kill "$server" 2>/dev/null || true; rm -rf "$out"' EXIT
sleep 1
fail=0
for page in index a-01 a-02 a-03 a-04 a-05; do
  npx -y lighthouse@12 "http://127.0.0.1:$port/$page.html" \
    --only-categories=accessibility --output=json --output-path="$out/$page.json" \
    --quiet --chrome-flags="--headless=new --no-sandbox" >/dev/null 2>&1
  score="$(node -e 'const r=require(process.argv[1]);console.log(Math.round(r.categories.accessibility.score*100))' "$out/$page.json")"
  echo "$page: accessibility $score"
  if [ "$score" -lt 100 ]; then
    node -e 'const r=require(process.argv[1]);for(const a of Object.values(r.audits))if(a.score!==null&&a.score<1&&a.scoreDisplayMode==="binary")console.log("  - "+a.id+": "+a.title)' "$out/$page.json"
    fail=1
  fi
done
exit "$fail"
