#!/usr/bin/env python3
"""Collect the hardware, kernel and CPU-pinning blocks for a result file.

Usage:
  hwinfo.py                       print {hardware, kernel, cpu_pinning} as JSON
  hwinfo.py --pin app=2-3 --pin loadgen=4-5
                                  also record which CPUs each role was pinned to
  hwinfo.py --text                print a short human-readable block

Linux: reads lscpu -J, uname, /proc, /sys and the process's own cpuset.
macOS: reads sysctl so the lib can be tested on the Mac, but every field that
needs Linux (BTF, PSI, pinning) is reported as unavailable, not guessed.
Stdlib only, so it runs before `make bench-deps`.
"""
import argparse
import json
import os
import platform
import re
import shutil
import subprocess
import sys


def run(cmd):
    try:
        out = subprocess.run(cmd, capture_output=True, text=True, timeout=10)
    except (OSError, subprocess.TimeoutExpired):
        return None
    if out.returncode != 0:
        return None
    return out.stdout.strip()


def read(path):
    try:
        with open(path) as f:
            return f.read().strip()
    except OSError:
        return None


def os_release():
    text = read("/etc/os-release") or ""
    m = re.search(r'^PRETTY_NAME="?([^"\n]*)"?', text, re.M)
    return m.group(1) if m else None


def cmdline_flag(cmdline, name):
    m = re.search(r"(?:^|\s)" + re.escape(name) + r"=(\S+)", cmdline or "")
    return m.group(1) if m else None


def lscpu_fields():
    raw = run(["lscpu", "-J"])
    if not raw:
        return {}
    fields = {}
    for item in json.loads(raw).get("lscpu", []):
        key = item.get("field", "").rstrip(":")
        fields[key] = item.get("data")
        for child in item.get("children", []) or []:
            fields[child.get("field", "").rstrip(":")] = child.get("data")
    return fields


def to_int(v):
    try:
        return int(str(v).strip())
    except (TypeError, ValueError):
        return None


def own_cgroup_cpuset():
    cg = read("/proc/self/cgroup") or ""
    m = re.search(r"^0::(.*)$", cg, re.M)
    if not m:
        return None
    path = "/sys/fs/cgroup" + m.group(1).rstrip("/")
    return read(os.path.join(path, "cpuset.cpus.effective"))


def linux(pins):
    ls = lscpu_fields()
    meminfo = read("/proc/meminfo") or ""
    m = re.search(r"^MemTotal:\s+(\d+) kB", meminfo, re.M)
    mem_bytes = int(m.group(1)) * 1024 if m else None
    cmdline = read("/proc/cmdline") or ""
    status = read("/proc/self/status") or ""
    m = re.search(r"^Cpus_allowed_list:\s*(\S+)", status, re.M)
    allowed = m.group(1) if m else None

    virt = run(["systemd-detect-virt"]) or ls.get("Hypervisor vendor") or "unknown"
    smt = read("/sys/devices/system/cpu/smt/active")

    hardware = {
        "arch": platform.machine(),
        "cpu_model": ls.get("Model name") or "unknown",
        "sockets": to_int(ls.get("Socket(s)")),
        "cores_per_socket": to_int(ls.get("Core(s) per socket")),
        "threads_per_core": to_int(ls.get("Thread(s) per core")),
        "logical_cpus": to_int(ls.get("CPU(s)")) or os.cpu_count(),
        "numa_nodes": to_int(ls.get("NUMA node(s)")),
        "mem_total_bytes": mem_bytes,
        "smt_active": None if smt is None else smt == "1",
        "cpu_governor": read("/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor"),
        "virtualization": virt,
        "source": "lscpu -J, /proc/meminfo, systemd-detect-virt",
    }
    kernel = {
        "os": platform.system(),
        "distro": os_release(),
        "release": platform.release(),
        "version": platform.version(),
        "btf": os.path.exists("/sys/kernel/btf/vmlinux"),
        "psi": read("/proc/pressure/cpu") is not None,
        "cgroup": "v2" if os.path.exists("/sys/fs/cgroup/cgroup.controllers") else "v1-or-none",
        "bpf_stats_enabled": read("/proc/sys/kernel/bpf_stats_enabled"),
        "cmdline_isolcpus": cmdline_flag(cmdline, "isolcpus"),
        "cmdline_nohz_full": cmdline_flag(cmdline, "nohz_full"),
    }
    cpu_pinning = {
        "method": "taskset" if pins else "none",
        "supported": shutil.which("taskset") is not None,
        "process_allowed_cpus": allowed,
        "cgroup_cpuset": own_cgroup_cpuset(),
        "isolcpus": kernel["cmdline_isolcpus"],
        "roles": pins,
    }
    return hardware, kernel, cpu_pinning


def sysctl(name):
    return run(["sysctl", "-n", name])


def darwin(pins):
    hardware = {
        "arch": platform.machine(),
        "cpu_model": sysctl("machdep.cpu.brand_string") or "unknown",
        "sockets": None,
        "cores_per_socket": None,
        "threads_per_core": None,
        "logical_cpus": to_int(sysctl("hw.logicalcpu")) or os.cpu_count(),
        "physical_cpus": to_int(sysctl("hw.physicalcpu")),
        "perf_levels": to_int(sysctl("hw.nperflevels")),
        "numa_nodes": None,
        "mem_total_bytes": to_int(sysctl("hw.memsize")),
        "smt_active": None,
        "cpu_governor": None,
        "virtualization": "none (macOS host)",
        "source": "sysctl",
    }
    kernel = {
        "os": "Darwin",
        "distro": "macOS " + (platform.mac_ver()[0] or "unknown"),
        "release": platform.release(),
        "version": platform.version(),
        "btf": False,
        "psi": False,
        "cgroup": "none",
        "bpf_stats_enabled": None,
        "cmdline_isolcpus": None,
        "cmdline_nohz_full": None,
    }
    cpu_pinning = {
        "method": "none",
        "supported": False,
        "process_allowed_cpus": None,
        "cgroup_cpuset": None,
        "isolcpus": None,
        "roles": pins,
        "note": "macOS has no taskset or cpusets; numbers from this host are not pinned",
    }
    return hardware, kernel, cpu_pinning


def collect(pins=None):
    pins = pins or {}
    if platform.system() == "Linux":
        hw, k, p = linux(pins)
    elif platform.system() == "Darwin":
        hw, k, p = darwin(pins)
    else:
        sys.exit("hwinfo: unsupported OS " + platform.system())
    return {"hardware": hw, "kernel": k, "cpu_pinning": p}


def parse_pins(items):
    pins = {}
    for item in items or []:
        if "=" not in item:
            sys.exit("--pin wants role=cpulist, got " + item)
        role, cpus = item.split("=", 1)
        if not re.fullmatch(r"[0-9]+([-,][0-9]+)*", cpus):
            sys.exit("--pin cpulist must look like 2-3 or 2,4,6, got " + cpus)
        pins[role] = cpus
    return pins


def text_block(info):
    hw, k, p = info["hardware"], info["kernel"], info["cpu_pinning"]
    mem = hw.get("mem_total_bytes")
    mem_s = f"{mem / 2**30:.1f} GiB" if mem else "unknown"
    roles = ", ".join(f"{r}={c}" for r, c in p["roles"].items()) or "none"
    lines = [
        f"hardware : {hw['cpu_model']} ({hw['arch']}), {hw['logical_cpus']} logical CPUs, {mem_s}",
        f"           virtualization: {hw['virtualization']}, SMT: {hw['smt_active']}, governor: {hw['cpu_governor']}",
        f"kernel   : {k['os']} {k['release']} ({k['distro']})",
        f"           BTF: {k['btf']}, PSI: {k['psi']}, cgroup: {k['cgroup']}",
        f"pinning  : method={p['method']}, supported={p['supported']}, allowed={p['process_allowed_cpus']}, isolcpus={p['isolcpus']}",
        f"           roles: {roles}",
    ]
    return "\n".join(lines)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--pin", action="append", help="role=cpulist, repeatable")
    ap.add_argument("--text", action="store_true", help="human-readable output")
    args = ap.parse_args()
    info = collect(parse_pins(args.pin))
    if args.text:
        print(text_block(info))
    else:
        print(json.dumps(info, indent=2))


if __name__ == "__main__":
    main()
