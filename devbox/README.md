# devbox/

The Linux dev VM where eBPF and per-pod PSI work. **Owner:** M0.

## Why a VM

- macOS can't load eBPF programs or expose Linux PSI, so everything kernel-side runs in Linux.
- **Lima** with Apple's Virtualization framework (`vmType: vz`), Ubuntu 24.04 LTS arm64.
- kind runs **inside** the VM. kind nodes are containers sharing the VM's kernel, so probes and per-pod `cpu.pressure` work there.
- Not Docker Desktop's VM: we don't control its kernel config or boot flags (its kernel is recorded once in `docker-desktop-kernel.txt`).

## Files

- `lantern.yaml`: Lima config.
  - 8 CPUs, 16 GiB, 100 GiB disk (the Mac has 16 cores and 64 GB).
  - The `lantern/` folder is mounted writable at the same path (virtiofs), added by `make devbox-up`.
  - Provisions Docker engine (`docker.io`), kind, kubectl, helm (latest releases at build time), bpftool and linux-tools, clang/llvm, libbpf headers, Go (latest), Rust (rustup: stable + nightly with `rust-src`) and `bpf-linker`.
- `check.sh`: prints and checks kernel version, BTF, PSI (`/proc/pressure/cpu`, `CONFIG_PSI`), cgroup v2, `bpftool prog list` as root, the toolchain, and that a kind pod's `cpu.pressure` is readable from the kind node.
  - It creates a throwaway kind cluster `lantern-m0-check` and deletes it after (`KEEP_CLUSTER=1` keeps it).
- `check-output.txt`: the saved output of the last `make devbox-check`.
- `docker-desktop-check.sh` and `docker-desktop-kernel.txt`: the one-off Docker Desktop record.

## Use it

- One-time install on the Mac:

```bash
brew install lima
```

- Create or start the VM (first run downloads the image and provisions; building `bpf-linker` is the slow part):

```bash
make devbox-up
```

- Run the checks (from the Mac or inside the VM; output saved to `devbox/check-output.txt`):

```bash
make devbox-check
```

- Open a shell in the VM, already in this folder:

```bash
make devbox-shell
```

- Stop or delete it:

```bash
make devbox-stop
```

```bash
make devbox-delete
```

## Notes

- Inside the VM, Go and Rust are on `PATH` in login shells (`bash -l`); `make devbox-shell` gives one.
- The first login after provisioning has the `docker` group; if `docker info` says permission denied, run `limactl stop lantern` then `make devbox-up`.
- Provisioning logs are in the VM at `/var/log/cloud-init-output.log`.
- Files on the Mac and in the VM are the same files (shared mount), so edit on the Mac and build in the VM.
