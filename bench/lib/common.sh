# Shared shell helpers for bench scripts. Source this file; do not run it.
#
# Every experiment script does:
#   source "$(dirname "$0")/lib/common.sh"
# and then either runs its experiment and calls `bench_write_result`,
# or calls `bench_stub` with what it is waiting for.

set -euo pipefail

BENCH_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LANTERN_DIR="$(cd "$BENCH_DIR/.." && pwd)"
BENCH_VENV="${BENCH_VENV:-$BENCH_DIR/.venv}"

# Exit codes:
#   0  ran and wrote a result file
#   1  ran and failed
#   2  not ready: an input (harness, agent, collector, ...) does not exist yet
BENCH_EXIT_NOT_READY=2

bench_log() { printf '[bench] %s\n' "$*" >&2; }
bench_die() { printf '[bench] ERROR: %s\n' "$*" >&2; exit 1; }

# Python with the bench requirements (jsonschema, hdrhistogram).
bench_python() {
  if [[ -x "$BENCH_VENV/bin/python" ]]; then
    "$BENCH_VENV/bin/python" "$@"
  else
    bench_die "bench venv missing at $BENCH_VENV. Run: make bench-deps"
  fi
}

# Fail with exit code 2 and a clear reason.
bench_not_ready() {
  printf '[bench] NOT READY: %s\n' "$*" >&2
  exit "$BENCH_EXIT_NOT_READY"
}

bench_need_linux() {
  [[ "$(uname -s)" == "Linux" ]] || bench_not_ready \
    "this experiment needs Linux (eBPF, PSI, taskset). Run it in the dev VM: limactl shell lantern"
}

# bench_need_path <path relative to lantern/> <who provides it>
bench_need_path() {
  local path="$1" who="$2"
  [[ -e "$LANTERN_DIR/$path" ]] || bench_not_ready "needs $who ($path not found)"
}

# bench_need_cmd <command> <hint>
bench_need_cmd() {
  command -v "$1" >/dev/null 2>&1 || bench_not_ready "needs command '$1' ($2)"
}

# bench_need_make_target <target> <who provides it>
bench_need_make_target() {
  local target="$1" who="$2"
  make -C "$LANTERN_DIR" -n "$target" >/dev/null 2>&1 || bench_not_ready \
    "needs $who (make target '$target' does not exist yet)"
}

# Stub body: experiment script not written yet.
# bench_stub <experiment id> <owning session> <one-line what it will do>
bench_stub() {
  local id="$1" owner="$2" what="$3"
  bench_not_ready "$id script body not written yet (owner: $owner). It will: $what"
}

# Run a command pinned to a CPU list (Linux taskset). Records nothing by itself:
# pass the same list to result.py with --pin <role>=<cpus>.
# bench_pin <cpulist> <command...>
bench_pin() {
  local cpus="$1"; shift
  bench_need_cmd taskset "util-linux; apt install util-linux"
  taskset -c "$cpus" "$@"
}

# Write a result file. All arguments go to bench/lib/result.py write.
bench_write_result() {
  bench_python "$BENCH_DIR/lib/result.py" write "$@"
}
