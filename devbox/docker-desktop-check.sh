#!/usr/bin/env bash
# Records once whether Docker Desktop's own VM kernel has BTF and PSI. For the record only:
# Lantern uses the Lima VM, not Docker Desktop. Run on the Mac with Docker Desktop started.

set -uo pipefail

echo "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "docker-server: $(docker version --format '{{.Server.Version}}')"
echo "docker-os: $(docker info --format '{{.OperatingSystem}}')"
docker run --rm --privileged alpine:3 sh -c '
  echo "kernel: $(uname -r)"
  if [ -r /sys/kernel/btf/vmlinux ]; then echo "btf: present"; else echo "btf: missing"; fi
  if [ -r /proc/pressure/cpu ]; then echo "psi: readable"; sed "s/^/  /" /proc/pressure/cpu; else echo "psi: missing"; fi
  echo "cgroup: $(awk "\$2 == \"/sys/fs/cgroup\" {print \$3}" /proc/mounts)"
'
