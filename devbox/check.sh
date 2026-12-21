#!/usr/bin/env bash
# M0 dev box check. Run inside the Lima VM (make devbox-check does this for you).
# Prints each fact, marks PASS or FAIL, exits non-zero if anything failed.
# Creates a throwaway kind cluster to prove a pod's cpu.pressure is readable, then deletes it
# (set KEEP_CLUSTER=1 to keep it).

set -uo pipefail

CLUSTER="${CLUSTER:-lantern-m0-check}"
KEEP_CLUSTER="${KEEP_CLUSTER:-0}"
FAILS=0

pass() { printf 'PASS  %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1"; FAILS=$((FAILS + 1)); }
info() { printf 'INFO  %s\n' "$1"; }
section() { printf '\n== %s ==\n' "$1"; }

if [ "$(uname -s)" != "Linux" ]; then
  echo "check.sh must run inside the Lima VM (use: make devbox-check)" >&2
  exit 2
fi

section "host"
info "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
info "kernel: $(uname -r)"
info "arch: $(uname -m)"
info "os: $(. /etc/os-release && echo "$PRETTY_NAME")"
info "cpus: $(nproc)"
info "memory: $(awk '/MemTotal/ {printf "%.1f GiB", $2/1048576}' /proc/meminfo)"

section "BTF"
if [ -r /sys/kernel/btf/vmlinux ]; then
  pass "/sys/kernel/btf/vmlinux present ($(stat -c %s /sys/kernel/btf/vmlinux) bytes)"
else
  fail "/sys/kernel/btf/vmlinux missing"
fi

section "PSI"
if [ -r /proc/pressure/cpu ]; then
  pass "/proc/pressure/cpu readable"
  sed 's/^/      /' /proc/pressure/cpu
else
  fail "/proc/pressure/cpu not readable (PSI off? try psi=1 on the kernel cmdline)"
fi
KCONFIG="/boot/config-$(uname -r)"
if [ -r "$KCONFIG" ]; then
  PSI_LINES="$(grep -E '^(# )?CONFIG_PSI' "$KCONFIG")"
  printf '%s\n' "$PSI_LINES" | sed 's/^/      /'
  if grep -q '^CONFIG_PSI=y' "$KCONFIG"; then pass "CONFIG_PSI=y"; else fail "CONFIG_PSI is not y"; fi
  if grep -q '^CONFIG_PSI_DEFAULT_DISABLED=y' "$KCONFIG"; then
    info "CONFIG_PSI_DEFAULT_DISABLED=y (PSI needs psi=1 on the cmdline)"
  fi
  grep -q '^CONFIG_DEBUG_INFO_BTF=y' "$KCONFIG" && pass "CONFIG_DEBUG_INFO_BTF=y" || fail "CONFIG_DEBUG_INFO_BTF is not y"
else
  fail "$KCONFIG not found"
fi
info "cmdline: $(cat /proc/cmdline)"

section "cgroup"
CGFS="$(stat -fc %T /sys/fs/cgroup)"
if [ "$CGFS" = "cgroup2fs" ]; then pass "cgroup v2 (stat -fc %T /sys/fs/cgroup = $CGFS)"; else fail "cgroup is $CGFS, want cgroup2fs"; fi
info "controllers: $(cat /sys/fs/cgroup/cgroup.controllers)"

section "bpftool (as root)"
if command -v bpftool >/dev/null; then
  info "$(sudo bpftool version 2>&1 | head -1)"
  if OUT="$(sudo bpftool prog list 2>&1)"; then
    pass "sudo bpftool prog list ran ($(printf '%s\n' "$OUT" | grep -c '^[0-9]*:') programs loaded)"
  else
    fail "sudo bpftool prog list failed: $OUT"
  fi
else
  fail "bpftool not installed"
fi

section "toolchain"
for c in docker kind kubectl helm clang go cargo rustup bpf-linker; do
  if command -v "$c" >/dev/null; then
    case "$c" in
      docker)  v="client $(docker version --format '{{.Client.Version}}' 2>/dev/null)" ;;
      kind)    v="$(kind version 2>&1)" ;;
      kubectl) v="$(kubectl version --client 2>&1 | head -1)" ;;
      helm)    v="$(helm version --short 2>&1)" ;;
      clang)   v="$(clang --version | head -1)" ;;
      go)      v="$(go version)" ;;
      cargo)   v="$(cargo --version)" ;;
      rustup)  v="$(rustup toolchain list | tr '\n' ' ')" ;;
      bpf-linker) v="$(bpf-linker --version 2>&1 | head -1)" ;;
    esac
    pass "$c: $v"
  else
    fail "$c not found on PATH"
  fi
done
if docker info >/dev/null 2>&1; then pass "docker daemon reachable without sudo (server $(docker version --format '{{.Server.Version}}'))"; else fail "docker daemon not reachable (log out and in again for the docker group?)"; fi

section "kind: pod cpu.pressure readable from the node"
if ! docker info >/dev/null 2>&1; then
  fail "skipped: docker not usable"
else
  CREATED=0
  if ! kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
    kind create cluster --name "$CLUSTER" --wait 120s >/dev/null 2>&1 && CREATED=1 || fail "kind create cluster failed"
  fi
  if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
    CTX="kind-$CLUSTER"
    NODE="$CLUSTER-control-plane"
    info "node image: $(docker inspect -f '{{.Config.Image}}' "$NODE")"
    info "node kernel (shared with VM): $(docker exec "$NODE" uname -r)"
    kubectl --context "$CTX" run psi-probe --image=registry.k8s.io/pause:3.10 --restart=Never >/dev/null 2>&1
    if kubectl --context "$CTX" wait --for=condition=Ready pod/psi-probe --timeout=120s >/dev/null 2>&1; then
      UID_="$(kubectl --context "$CTX" get pod psi-probe -o jsonpath='{.metadata.uid}')"
      CID="$(kubectl --context "$CTX" get pod psi-probe -o jsonpath='{.status.containerStatuses[0].containerID}')"
      CID="${CID#containerd://}"
      POD_SLICE="$(docker exec "$NODE" sh -c "find /sys/fs/cgroup -type d -name '*pod${UID_//-/_}.slice' | head -1")"
      CTR_SCOPE="$(docker exec "$NODE" sh -c "find /sys/fs/cgroup -type d -name '*${CID}.scope' | head -1")"
      for d in "$POD_SLICE" "$CTR_SCOPE"; do
        if [ -n "$d" ] && P="$(docker exec "$NODE" cat "$d/cpu.pressure" 2>&1)"; then
          pass "readable: $d/cpu.pressure"
          printf '%s\n' "$P" | sed 's/^/      /'
        else
          fail "cpu.pressure not readable under '${d:-<cgroup not found>}'"
        fi
      done
    else
      fail "pod psi-probe did not become Ready"
    fi
    if [ "$KEEP_CLUSTER" != "1" ] && [ "$CREATED" = "1" ]; then
      kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 && info "deleted kind cluster $CLUSTER"
    else
      kubectl --context "$CTX" delete pod psi-probe --wait=false >/dev/null 2>&1
      info "kept kind cluster $CLUSTER"
    fi
  fi
fi

section "result"
if [ "$FAILS" -eq 0 ]; then
  echo "ALL CHECKS PASSED"
else
  echo "$FAILS CHECK(S) FAILED"
fi
exit "$FAILS"
