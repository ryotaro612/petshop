# petshop: the work app (Go + Datastar), shipped as one binary. Run from the repo root.

.DEFAULT_GOAL := help

# Settings: override on the command line, e.g. make dev REMBG_DEVICE=gpu.
DATASTAR_VERSION ?= v1.0.5
PYTHON ?= python3
# rembg's ONNX runtime: cpu, or gpu for NVIDIA CUDA (Linux and Windows only; on macOS it installs no runtime).
REMBG_DEVICE ?= cpu
# The Cloudflare R2 bucket step 3 uploads images to for Runpod, passed as -r2-bucket, e.g. make run R2_BUCKET=petshop.
R2_BUCKET ?=
# The SQLite file make dev keeps its data in, apart from production's, e.g. make dev DEV_DB=tmp/try.sqlite.
DEV_DB ?= dev.sqlite
# Flags for the app in make dev and make run, e.g. make dev ARGS="-port 9000".
ARGS ?=

# Internal names, lower case by the GNU Make convention.
venv := .venv
# The rembg command the app runs (its -rembg flag defaults to this path).
rembg := $(venv)/bin/rembg
# The MP4 the fake Runpod returns for every video (the path the app uses unless -fake-video gives another; tmp/ and *.mp4 are not committed), made with ffmpeg: 3 seconds at 24 fps like WAN 2.5's, a box
# that moves in a loop on a flat chroma key, so step 4 can cut its frames out.
fake_video := tmp/fake-video.mp4
# rembg's default model, where `rembg d` stores it (~/.rembg unless REMBG_HOME or U2NET_HOME is set).
rembg_model := $(HOME)/.rembg/models/bria-rmbg/bria-rmbg.onnx
# Go code that templ generates next to each .templ file.
templ_go := $(patsubst %.templ,%_templ.go,$(wildcard */*.templ */*/*.templ))
# Files the app package embeds and serves under /static/.
# Page stylesheets: every web/*.css, copied to app/static/.
page_css := $(patsubst web/%.css,app/static/%.css,$(wildcard web/*.css))
assets := app/static/datastar.js app/static/carbon.js app/static/carbon.css $(page_css)

##@ Development

dev: $(assets) $(rembg_model) $(fake_video) ## run the app with live reload (port 8790 unless ARGS sets -port) with a fake Runpod and R2, since it passes no -r2-bucket, so it needs no secrets and nothing is billed; its data is in DEV_DB
	go tool air -- -db "$(DEV_DB)" $(ARGS)

build: $(assets) $(templ_go) ## build the single binary bin/petshop (serves http://127.0.0.1:8790)
	go build -o bin/petshop .

run: build $(rembg_model) $(fake_video) ## start bin/petshop against the real Runpod and R2, with R2_BUCKET and the secrets in the environment (see README.md); video requests are billed. Without one of them it fakes both, as make dev does
	./bin/petshop -r2-bucket "$(R2_BUCKET)" $(ARGS)

test: $(assets) $(templ_go) ## run the unit and browser tests in parallel with the race detector (installs Chromium on first use)
	go tool playwright install chromium
	go test -race ./...

clean: ## remove everything the build generates or installs in the repository (keeps the rembg model in ~/.rembg)
	rm -rf bin app/static $(templ_go) web/node_modules $(venv)

.PHONY: dev build run test clean

$(fake_video):
	mkdir -p $(@D)
	ffmpeg -v error -y -f lavfi -i color=c=0x00FF00:s=480x832:r=24:d=3 -f lavfi -i color=c=0xC04040:s=160x320:r=24:d=3 \
		-filter_complex "overlay=x='160+80*sin(2*PI*t/3)':y='256+60*sin(4*PI*t/3)'" -c:v libx264 -pix_fmt yuv420p $@

%_templ.go: %.templ
	go tool templ generate -f $<

# Assets (written to app/static/, embedded by the app package, served under /static/)

# Order-only (| app/static): create the directory, but never rebuild because its timestamp changed.
app/static:
	mkdir -p $@

# Download Datastar.
app/static/datastar.js: Makefile | app/static
	curl -fsSL -o $@ https://cdn.jsdelivr.net/gh/starfederation/datastar@$(DATASTAR_VERSION)/bundles/datastar.js

# Bundle the Carbon Web Components and theme imported by web/src/carbon.js.
app/static/carbon.js: web/node_modules web/src/carbon.js web/src/theme.scss web/vite.config.js
	cd web && pnpm build

# The same Vite run writes carbon.css (the theme tokens) next to carbon.js.
app/static/carbon.css: app/static/carbon.js

# Copy a page stylesheet from web/.
app/static/%.css: web/%.css | app/static
	cp $< $@

web/node_modules: web/package.json web/pnpm-lock.yaml
	cd web && pnpm install --frozen-lockfile
	touch $@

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
