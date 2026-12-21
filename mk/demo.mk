# WS-C: the demo drawing set (static site in demo/).

DEMO_PORT ?= 8765

.PHONY: demo-serve demo-fixtures demo-a11y

demo-serve: ## Serve demo/ on http://127.0.0.1:$(DEMO_PORT)/ (fetch needs HTTP, not file://)
	python3 -m http.server $(DEMO_PORT) --bind 127.0.0.1 --directory demo

demo-fixtures: ## Rewrite the FIXTURE result files (every value [X])
	node demo/fixtures/make-fixtures.mjs

demo-a11y: ## Lighthouse accessibility check on every sheet; fails below 100
	demo/check-a11y.sh $(DEMO_PORT)
