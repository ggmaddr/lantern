# Root Makefile: written once by M0. Do not add targets here.
# Each workstream adds its own mk/<name>.mk (see mk/README.md).

.DEFAULT_GOAL := help

include $(wildcard mk/*.mk)

.PHONY: help
help: ## List every target with its description
	@grep -h -E '^[a-zA-Z0-9_.-]+:.*## ' $(MAKEFILE_LIST) \
	  | sort \
	  | awk 'BEGIN {FS = ":.*## "}; {printf "  %-30s %s\n", $$1, $$2}'
