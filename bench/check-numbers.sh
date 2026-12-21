#!/usr/bin/env bash
# List numbers in README.md, DESIGN.md and demo/ that are not linked to a
# result file in bench/results/. Exit 1 if any are found.
#
# Usage:
#   bench/check-numbers.sh                    default paths
#   bench/check-numbers.sh --strict           flag every number
#   bench/check-numbers.sh PLAN.md docs/      other paths (relative to lantern/)
#
# Rules are in bench/lib/check_numbers.py. Known non-result numbers go in
# bench/check-numbers.allow (one regex per line) or get a
# <!-- num-ok: reason --> marker on their line.
set -euo pipefail
BENCH_DIR="$(cd "$(dirname "$0")" && pwd)"
exec python3 "$BENCH_DIR/lib/check_numbers.py" \
  --lantern-dir "$(cd "$BENCH_DIR/.." && pwd)" \
  --allow "$BENCH_DIR/check-numbers.allow" \
  "$@"
