# WS-F: bench pipeline. Every number in README, DESIGN.md, demo and resume
# comes from a file these targets write into bench/results/<date>-<commit>/.
# Experiment scripts exit 2 ("not ready") until their inputs exist.

BENCH_PY := bench/.venv/bin/python
BENCH_EXPERIMENTS := e1 e1b e2 e3 e4 e5 e6 e7 e8 e9 e10 e11

.PHONY: bench bench-deps bench-hw bench-selftest bench-validate bench-check-numbers \
        $(addprefix bench-,$(BENCH_EXPERIMENTS))

bench-deps: ## Create bench/.venv with jsonschema and hdrhistogram
	python3 -m venv bench/.venv
	$(BENCH_PY) -m pip install --quiet --upgrade pip
	$(BENCH_PY) -m pip install --quiet -r bench/requirements.txt

bench-hw: ## Print the hardware, kernel and CPU-pinning block for this host
	python3 bench/lib/hwinfo.py --text

bench-selftest: ## e0: run the whole pipeline on a tiny real workload and check the schema
	bash bench/selftest.sh

bench-validate: ## Validate every result file in bench/results/ against the schema
	@files=$$(find bench/results -name '*.json' -type f | sort); \
	if [ -z "$$files" ]; then echo "bench-validate: no result files yet"; exit 0; fi; \
	echo "$$files" | tr '\n' '\0' | xargs -0 $(BENCH_PY) bench/lib/result.py validate

bench-check-numbers: ## List numbers in README.md, DESIGN.md and demo/ not linked to a result file
	bash bench/check-numbers.sh

bench-e1: ## E1 attribution accuracy (stub until M4)
	bash bench/e1-attribution.sh
bench-e1b: ## E1b per-pod vs per-service (stub until M4)
	bash bench/e1b-per-pod.sh
bench-e2: ## E2 two faults at once (stub until M5)
	bash bench/e2-two-faults.sh
bench-e3: ## E3 no kernel signal (stub until M5)
	bash bench/e3-no-kernel-signal.sh
bench-e4: ## E4 false alarms (stub until M5)
	bash bench/e4-false-alarms.sh
bench-e5: ## E5 overhead (stub until M5)
	bash bench/e5-overhead.sh
bench-e6: ## E6 portability on kind, GKE, EKS (stub until M5)
	bash bench/e6-portability.sh
bench-e7: ## E7 Pressure four arms (stub until M7)
	bash bench/e7-four-arms.sh
bench-e8: ## E8 self-throttling (stub until M6)
	bash bench/e8-self-throttle.sh
bench-e9: ## E9 signal speed, agent vs kubelet PSI (stub until M6)
	bash bench/e9-signal-speed.sh
bench-e10: ## E10 L3 thrash, honest negative (stub until M5)
	bash bench/e10-l3-thrash.sh
bench-e11: ## E11 time to root cause, qualitative (stub, owner not assigned)
	bash bench/e11-time-to-root-cause.sh

bench: ## Run every experiment E1-E11, then validate and list the outcome of each
	@ok=""; notready=""; failed=""; \
	for e in $(BENCH_EXPERIMENTS); do \
	  bash bench/$$e-*.sh; rc=$$?; \
	  case $$rc in 0) ok="$$ok $$e";; 2) notready="$$notready $$e";; *) failed="$$failed $$e";; esac; \
	done; \
	echo "bench: ok:[$$ok ] not ready:[$$notready ] failed:[$$failed ]"; \
	$(MAKE) --no-print-directory bench-validate; \
	[ -z "$$notready$$failed" ]
