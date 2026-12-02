# petshop: the work app (Go + Datastar), shipped as one binary. Run from the repo root.

.DEFAULT_GOAL := help

DATASTAR_VERSION := v1.0.5
# Files the app package embeds and serves under /static/.
ASSETS := app/static/datastar.js app/static/carbon.js app/static/carbon.css app/static/app.css

##@ App

dev: $(ASSETS) ## run the app with live reload on http://127.0.0.1:8790, with the secrets from .env (op run)
	op run --env-file .env -- go tool air

build: $(ASSETS) ## build the single binary bin/petshop (serves http://127.0.0.1:8790)
	go tool templ generate
	go build -o bin/petshop .

run: build ## start bin/petshop with the secrets that .env references in 1Password (op run)
	op run --env-file .env -- ./bin/petshop

test: $(ASSETS) ## run the unit and browser tests in parallel with the race detector (installs Chromium on first use)
	go tool templ generate
	go tool playwright install chromium
	go test -race ./...

clean: ## remove build output and downloaded assets
	rm -rf bin app/static

.PHONY: dev build run test clean

##@ Assets (written to app/static/, embedded by the app package, served under /static/)

# Order-only (| app/static): create the directory, but never rebuild because its timestamp changed.
app/static:
	mkdir -p $@

app/static/datastar.js: Makefile | app/static ## download Datastar
	curl -fsSL -o $@ https://cdn.jsdelivr.net/gh/starfederation/datastar@$(DATASTAR_VERSION)/bundles/datastar.js

app/static/carbon.js: web/node_modules web/src/carbon.js web/src/theme.scss web/vite.config.js ## bundle the Carbon Web Components and theme imported by web/src/carbon.js
	cd web && pnpm build

# The same Vite run writes carbon.css (the theme tokens) next to carbon.js.
app/static/carbon.css: app/static/carbon.js

app/static/app.css: web/app.css | app/static ## copy the page styles
	cp web/app.css $@

web/node_modules: web/package.json web/pnpm-lock.yaml
	cd web && pnpm install --frozen-lockfile
	touch $@

##@ Help
.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9.\/-]+:.*?##/ { printf "  \033[36m%-24s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
