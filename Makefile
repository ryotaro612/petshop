# petshop: the work app (Go + Datastar), shipped as one binary. Run from the repo root.

.DEFAULT_GOAL := help

# asdf's golang set-env can export a wrong GOROOT; let go find its own.
unexport GOROOT

VERSION ?= $(shell git describe --always --dirty 2>/dev/null || echo dev)

##@ App

dev: ## run the app with live reload on http://127.0.0.1:8790
	go tool air

build: ## build the single binary bin/petshop (serves http://127.0.0.1:8790)
	go build -ldflags "-X main.version=$(VERSION)" -o bin/petshop ./cmd/petshop

clean: ## remove build output
	rm -rf bin tmp

.PHONY: dev build clean

##@ Help
.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
