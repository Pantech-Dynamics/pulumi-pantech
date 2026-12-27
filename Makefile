# Build the Pantech Pulumi provider and its SDKs.
#
# Main targets:
#   make tfgen        generate provider/cmd/pulumi-resource-pantech/schema.json
#   make provider     build bin/pulumi-resource-pantech
#   make build_sdks   generate and build the Node.js, Python and Go SDKs
#   make test         run the provider tests
#   make lint         run golangci-lint on the provider
#
# The upstream Terraform provider is a normal Go module dependency. To build
# against a local checkout of it, point GOWORK at a go.work file kept OUTSIDE
# this repository (see CONTRIBUTING.md and scripts/dev-workspace.sh).

PACK            := pantech
ORG             := Pantech-Dynamics
PROJECT         := github.com/$(ORG)/pulumi-$(PACK)
PROVIDER_PATH   := provider
VERSION_PATH    := $(PROVIDER_PATH)/pkg/version.Version
CODEGEN         := pulumi-tfgen-$(PACK)
PROVIDER        := pulumi-resource-$(PACK)
WORKING_DIR     := $(shell pwd)
SHELL           := /bin/bash -o pipefail

# Release builds pass PROVIDER_VERSION without a leading "v", for example 0.1.0.
PROVIDER_VERSION ?= 0.1.0-alpha.0+dev
ifeq ($(shell echo $(PROVIDER_VERSION) | cut -c1),v)
$(error PROVIDER_VERSION should not start with a "v")
endif

LDFLAGS_PROJ_VERSION := -X $(PROJECT)/$(VERSION_PATH)=$(PROVIDER_VERSION)
LDFLAGS              := $(LDFLAGS_PROJ_VERSION) -s -w

# Code generation must never reach out to the network for plugins or converters.
GEN_ENVS := PULUMI_HOME=$(WORKING_DIR)/.pulumi \
	PULUMI_CONVERT=0 \
	PULUMI_DISABLE_AUTOMATIC_PLUGIN_ACQUISITION=1 \
	PULUMI_MISSING_DOCS_ERROR=false

_ := $(shell mkdir -p bin .pulumi)

.PHONY: all build tfgen schema tfgen_build provider test test_provider lint \
	generate_sdks build_sdks generate_nodejs build_nodejs generate_python build_python \
	generate_go build_go release_prep clean help

all: build

help:
	@sed -n '1,13p' Makefile

build: provider build_sdks

# ---- code generator and schema ----------------------------------------------

tfgen_build: bin/$(CODEGEN)
bin/$(CODEGEN): provider/*.go provider/go.* provider/cmd/$(CODEGEN)/*.go
	cd provider && go build -o $(WORKING_DIR)/bin/$(CODEGEN) -ldflags "$(LDFLAGS_PROJ_VERSION)" $(PROJECT)/$(PROVIDER_PATH)/cmd/$(CODEGEN)

tfgen: schema
schema: bin/$(CODEGEN)
	$(GEN_ENVS) $(WORKING_DIR)/bin/$(CODEGEN) schema --out provider/cmd/$(PROVIDER)

# ---- provider binary ---------------------------------------------------------

provider: bin/$(PROVIDER)
bin/$(PROVIDER): provider/*.go provider/go.* provider/cmd/$(PROVIDER)/*
	cd provider && CGO_ENABLED=0 go build -trimpath -o $(WORKING_DIR)/bin/$(PROVIDER) -ldflags "$(LDFLAGS)" $(PROJECT)/$(PROVIDER_PATH)/cmd/$(PROVIDER)

# ---- SDKs ----------------------------------------------------------------------

generate_sdks: generate_nodejs generate_python generate_go
build_sdks: build_nodejs build_python build_go

generate_nodejs: bin/$(CODEGEN)
	$(GEN_ENVS) $(WORKING_DIR)/bin/$(CODEGEN) nodejs --out sdk/nodejs/
	printf "module fake_nodejs_module // Exclude this directory from Go tools\n\ngo 1.17\n" > sdk/nodejs/go.mod

build_nodejs: generate_nodejs
	cd sdk/nodejs && \
		npm install --no-audit --no-fund --ignore-scripts && \
		npx --no-install tsc && \
		cp ../../README.md ../../LICENSE ../../NOTICE package.json ./bin/

generate_python: bin/$(CODEGEN)
	$(GEN_ENVS) $(WORKING_DIR)/bin/$(CODEGEN) python --out sdk/python/
	printf "module fake_python_module // Exclude this directory from Go tools\n\ngo 1.17\n" > sdk/python/go.mod
	cp README.md sdk/python/

build_python: generate_python
	cd sdk/python && \
		rm -rf ./bin/ ../python.bin/ && cp -R . ../python.bin && mv ../python.bin ./bin && \
		rm -rf ./bin/go.mod ./bin/venv && \
		python3 -m venv venv && \
		./venv/bin/python -m pip install --quiet build==1.2.2.post1 && \
		cd ./bin && \
		../venv/bin/python -m build .

generate_go: bin/$(CODEGEN)
	$(GEN_ENVS) $(WORKING_DIR)/bin/$(CODEGEN) go --out sdk/go/

build_go: generate_go
	cd sdk && go build ./go/...

# ---- release preparation -------------------------------------------------------
# Regenerates the schema and every SDK with a release version, for the release
# commit that the vX.Y.Z and sdk/vX.Y.Z tags point at:
#   make release_prep PROVIDER_VERSION=0.1.0

release_prep:
	@test "$(PROVIDER_VERSION)" != "0.1.0-alpha.0+dev" || { echo "set PROVIDER_VERSION=X.Y.Z"; exit 1; }
	rm -f bin/$(CODEGEN)
	$(MAKE) tfgen generate_sdks PROVIDER_VERSION=$(PROVIDER_VERSION)

# ---- tests and lint ------------------------------------------------------------

test: test_provider
test_provider:
	cd provider && go test -count=1 ./...

lint:
	cd provider && golangci-lint run -c ../.golangci.yml

clean:
	rm -rf bin sdk/nodejs/bin sdk/nodejs/node_modules sdk/python/bin sdk/python/venv .pulumi
