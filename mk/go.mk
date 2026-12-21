# WS-E: Go components (collector processor + OCB distro, metrics adapter,
# scheduler plugin). Owner: WS-E. Each component is its own Go module.

GO               ?= go
GO_MODULES       := collector/processor/lanternprocessor adapter scheduler
GO_BIN_DIR       := bin
GO_OCB_VERSION   := v0.167.0
GO_OCB           := collector/bin/builder
GO_COLLECTOR_BIN := collector/_build/otelcol-lantern
GO_KIND_CLUSTER  ?= lantern
GO_IMAGE_TAG     ?= dev

.PHONY: go-build go-build-modules go-test go-test-race go-test-grady go-vet go-fmt go-fmt-check \
        go-tidy go-collector go-collector-validate go-collector-smoke go-images go-scheduler-kind go-clean

go-build: go-build-modules go-collector ## Build the adapter, the scheduler and the OCB collector distro

go-build-modules: ## Compile every Go module and write bin/lantern-adapter, bin/lantern-scheduler
	@set -e; for m in $(GO_MODULES); do echo "== $$m"; (cd $$m && $(GO) build ./...); done
	cd adapter && $(GO) build -o ../$(GO_BIN_DIR)/lantern-adapter ./cmd/lantern-adapter
	cd scheduler && $(GO) build -o ../$(GO_BIN_DIR)/lantern-scheduler ./cmd/lantern-scheduler

go-test: ## Unit tests for every Go module (Grady's failing tests excluded)
	@set -e; for m in $(GO_MODULES); do echo "== $$m"; (cd $$m && $(GO) test ./...); done

go-test-race: ## Unit tests with the race detector
	@set -e; for m in $(GO_MODULES); do echo "== $$m"; (cd $$m && $(GO) test -race ./...); done

go-test-grady: ## Grady's failing tests for the TODO(grady) verdict, signal and score (fail until written)
	@rc=0; for m in $(GO_MODULES); do echo "== $$m"; (cd $$m && $(GO) test -tags grady ./...) || rc=1; done; exit $$rc

go-vet: ## go vet every Go module, with and without the grady tag
	@set -e; for m in $(GO_MODULES); do echo "== $$m"; (cd $$m && $(GO) vet ./... && $(GO) vet -tags grady ./...); done

go-fmt: ## gofmt -w every Go module
	gofmt -w $(GO_MODULES)

go-fmt-check: ## Fail if any Go file is not gofmt-clean
	@out="$$(gofmt -l $(GO_MODULES))"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

go-tidy: ## go mod tidy every Go module
	@set -e; for m in $(GO_MODULES); do (cd $$m && $(GO) mod tidy); done

$(GO_OCB):
	GOBIN="$(CURDIR)/collector/bin" $(GO) install go.opentelemetry.io/collector/cmd/builder@$(GO_OCB_VERSION)

go-collector: $(GO_OCB) ## Build the collector distro with OCB into collector/_build/otelcol-lantern
	cd collector && ./bin/builder --config builder-config.yaml

go-collector-validate: ## Validate the example collector configs against the built distro
	@set -e; for c in local gateway loadbalancer; do echo "== $$c"; \
	  LANTERN_AGENT_ENDPOINT='http://{node}:9464' TRACE_STORE_ENDPOINT=trace-store:4317 \
	  $(GO_COLLECTOR_BIN) validate --config collector/config/$$c.yaml; done

go-collector-smoke: ## Run the collector with config/local.yaml, send a slow span, expect lantern.verdict=unknown
	collector/smoke.sh

go-images: ## Build the three container images (tag GO_IMAGE_TAG, default dev)
	docker build -t lantern-collector:$(GO_IMAGE_TAG) collector
	docker build -t lantern-adapter:$(GO_IMAGE_TAG) adapter
	docker build -t lantern-scheduler:$(GO_IMAGE_TAG) scheduler

go-scheduler-kind: ## Load lantern-scheduler into kind (GO_KIND_CLUSTER), deploy it and schedule a test pod
	docker build -t lantern-scheduler:$(GO_IMAGE_TAG) scheduler
	kind load docker-image lantern-scheduler:$(GO_IMAGE_TAG) --name $(GO_KIND_CLUSTER)
	kubectl apply -f scheduler/deploy/kind/lantern-scheduler.yaml
	kubectl -n kube-system rollout status deploy/lantern-scheduler --timeout=120s
	kubectl apply -f scheduler/deploy/kind/test-pod.yaml
	kubectl wait --for=condition=PodScheduled pod/lantern-scheduler-test --timeout=60s
	kubectl get pod lantern-scheduler-test -o wide

go-clean: ## Remove Go build output
	rm -rf $(GO_BIN_DIR)/lantern-adapter $(GO_BIN_DIR)/lantern-scheduler collector/_build
