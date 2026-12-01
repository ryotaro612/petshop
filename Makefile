# petshop: the work app (Go + Datastar), shipped as one binary. Run from the repo root.

.DEFAULT_GOAL := help

DATASTAR_VERSION := v1.0.5
CARBON_VERSION := v2.68.0
# Carbon Web Components used by the templates: https://web-components.carbondesignsystem.com
CARBON_COMPONENTS := button
CARBON_URL := https://1.www.s81c.com/common/carbon/web-components/version/$(CARBON_VERSION)

##@ App

dev: tmp/datastar.js tmp/carbon ## run the app with live reload on http://127.0.0.1:8790
	go tool air

build: tmp/datastar.js tmp/carbon ## build the single binary bin/petshop (serves http://127.0.0.1:8790)
	go tool templ generate
	go build -o bin/petshop .

clean: ## remove build output and downloaded assets
	rm -rf bin tmp

.PHONY: dev build clean

##@ Assets (downloaded into tmp/, embedded by main.go, served under /static/)

tmp/datastar.js: Makefile ## download Datastar
	mkdir -p tmp
	curl -fsSL -o $@ https://cdn.jsdelivr.net/gh/starfederation/datastar@$(DATASTAR_VERSION)/bundles/datastar.js

# Each component file imports shared chunks ("./x.js"); fetch until none is missing.
tmp/carbon: Makefile ## download the Carbon Web Components in CARBON_COMPONENTS
	mkdir -p $@
	cd $@ && for c in $(CARBON_COMPONENTS); do curl -fsSL -O $(CARBON_URL)/$$c.min.js || exit 1; done && \
	while missing=$$(grep -ohE '"\./[^"]+\.js"' *.js | tr -d '"' | sed 's|^\./||' | sort -u | while read f; do [ -f "$$f" ] || echo "$$f"; done); [ -n "$$missing" ]; do \
		for f in $$missing; do curl -fsSL -O $(CARBON_URL)/$$f || exit 1; done; \
	done
	touch $@

##@ Help
.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9.\/-]+:.*?##/ { printf "  \033[36m%-24s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
