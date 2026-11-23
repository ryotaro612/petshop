# petshop: set up the repo so ComfyUI can be started with comfy-cli.
# Requires git, uv and Python 3.14 (see comfyui/.python-version). Run from the repo root.

.DEFAULT_GOAL := help

unexport VIRTUAL_ENV

# Dependencies come from comfyui/uv.lock, so comfy-cli only fetches ComfyUI itself.
# VIRTUAL_ENV makes comfy-cli run ComfyUI with comfyui/.venv instead of creating its own venv.
COMFY := VIRTUAL_ENV=$(CURDIR)/comfyui/.venv comfyui/.venv/bin/comfy-cli --workspace $(CURDIR)/comfyui/ComfyUI


##@ Run
launch: comfyui/ComfyUI ## start ComfyUI with comfy-cli, keeping settings and data in comfyui/
	mkdir -p comfyui/custom_nodes
	$(COMFY) launch -- --base-directory $(CURDIR)/comfyui

# Order-only: recreating the venv must not re-install ComfyUI.
comfyui/ComfyUI: comfyui/.venv/bin/comfy-cli
	$(COMFY) install 



$(CURDIR)/.venv/bin/comfy-cli: comfyui/pyproject.toml comfyui/uv.lock ## install comfy-cli into .venv/bin/comfy-cli
	cd $(CURDIR)/comfyui && uv venv && uv sync

##@ Clean

clean: ## remove 
	rm -rf comfyui/.venv comfyui/ComfyUI

.PHONY: launch clean

##@ Help
.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
