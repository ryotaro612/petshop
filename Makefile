# petshop: the work app (Go + Datastar), shipped as one binary. Run from the repo root.

.DEFAULT_GOAL := help

# Settings: override on the command line, e.g. make dev REMBG_DEVICE=cpu.
DATASTAR_VERSION ?= v1.0.5
PYTHON ?= python3
# rembg's ONNX runtime: cpu, or gpu for NVIDIA CUDA (Linux and Windows only; on macOS it installs no runtime).
REMBG_DEVICE ?= gpu

# Internal names, lower case by the GNU Make convention.
venv := .venv
# The rembg command the app runs (its -rembg flag defaults to this path).
rembg := $(venv)/bin/rembg
# rembg's default model, where `rembg d` stores it (~/.rembg unless REMBG_HOME or U2NET_HOME is set).
rembg_model := $(HOME)/.rembg/models/bria-rmbg/bria-rmbg.onnx
# Go code that templ generates next to each .templ file.
templ_go := $(patsubst %.templ,%_templ.go,$(wildcard app/*.templ))
# Files the app package embeds and serves under /static/.
assets := app/static/datastar.js app/static/carbon.js app/static/carbon.css app/static/app.css

##@ App

dev: $(assets) $(rembg) $(rembg_model) ## run the app with live reload on http://127.0.0.1:8790, with the secrets from .env (op run)
	op run --env-file .env -- go tool air

build: $(assets) $(templ_go) ## build the single binary bin/petshop (serves http://127.0.0.1:8790)
	go build -o bin/petshop .

run: build $(rembg) $(rembg_model) ## start bin/petshop with the secrets that .env references in 1Password (op run)
	op run --env-file .env -- ./bin/petshop

test: $(assets) $(templ_go) ## run the unit and browser tests in parallel with the race detector (installs Chromium on first use)
	go tool playwright install chromium
	go test -race ./...

clean: ## remove build output and downloaded assets
	rm -rf bin app/static

.PHONY: dev build run test clean

%_templ.go: %.templ
	go tool templ generate -f $<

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

##@ rembg (the app runs it to remove backgrounds; make dev and make run set it up)

# To change REMBG_DEVICE or upgrade rembg, delete .venv and run make dev again.
$(rembg):
	$(PYTHON) -m venv $(venv)
	$(venv)/bin/pip install "rembg[$(REMBG_DEVICE),cli]"

# About 1 GB.
$(rembg_model): | $(rembg)
	$(rembg) d bria-rmbg

##@ Help
.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9.\/-]+:.*?##/ { printf "  \033[36m%-24s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
