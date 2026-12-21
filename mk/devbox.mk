# M0: Lima dev box targets. Owner: M0.

DEVBOX_NAME ?= lantern
DEVBOX_YAML := devbox/lantern.yaml
DEVBOX_OS   := $(shell uname -s)

.PHONY: devbox-up devbox-shell devbox-stop devbox-delete devbox-check devbox-docker-desktop-check

devbox-up: ## Create or start the Lima dev VM (Ubuntu 24.04, 8 CPU, 16 GiB, repo mounted writable)
	@if limactl list -q 2>/dev/null | grep -qx '$(DEVBOX_NAME)'; then \
	  limactl start '$(DEVBOX_NAME)'; \
	else \
	  limactl start --name='$(DEVBOX_NAME)' --tty=false \
	    --set '.mounts=[{"location":"$(CURDIR)","mountPoint":"$(CURDIR)","writable":true}]' \
	    '$(DEVBOX_YAML)'; \
	fi

devbox-shell: ## Open a shell in the dev VM, in this folder
	limactl shell --workdir '$(CURDIR)' '$(DEVBOX_NAME)'

devbox-stop: ## Stop the dev VM
	limactl stop '$(DEVBOX_NAME)'

devbox-delete: ## Delete the dev VM (asks nothing; its disk is lost)
	limactl delete --force '$(DEVBOX_NAME)'

devbox-check: ## Check kernel, BTF, PSI, cgroup v2, bpftool and pod cpu.pressure in kind; saves devbox/check-output.txt
ifeq ($(DEVBOX_OS),Linux)
	bash -o pipefail -c './devbox/check.sh 2>&1 | tee devbox/check-output.txt'
else
	bash -o pipefail -c "limactl shell --workdir '$(CURDIR)' '$(DEVBOX_NAME)' bash -lc './devbox/check.sh' 2>&1 | tee devbox/check-output.txt"
endif

devbox-docker-desktop-check: ## Record once whether Docker Desktop's VM kernel has BTF and PSI (Mac only)
	@docker pull -q alpine:3 >/dev/null
	bash devbox/docker-desktop-check.sh 2>&1 | tee devbox/docker-desktop-kernel.txt
