# Quiesce build and development entrypoints.

SHELL := /bin/bash
.DEFAULT_GOAL := help

IMG ?= ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator:dev
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
ENVTEST_K8S_VERSION ?= 1.34.x
GOLANGCI_LINT ?= golangci-lint

LDFLAGS := -s -w \
	-X github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/version.Version=$(VERSION) \
	-X github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/version.GitCommit=$(GIT_COMMIT) \
	-X github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/version.BuildDate=$(BUILD_DATE)

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nQuiesce targets:\n\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
	@printf "\nEnvironment: IMG=$(IMG), VERSION=$(VERSION)\n\n"

##@ Development

.PHONY: all
all: build ## Build the manager binary

.PHONY: fmt
fmt: ## Format Go code
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

.PHONY: fmt-check
fmt-check: ## Fail if Go code is not formatted
	@out=$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*')); \
	if [ -n "$$out" ]; then echo "gofmt required for:"; echo "$$out"; exit 1; fi

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: test
test: vet ## Run unit tests with race detection
	go test ./... -race -coverpkg=./... -coverprofile=cover.out -covermode=atomic
	@go tool cover -func=cover.out | tail -1

.PHONY: test-integration
test-integration: ## Run envtest integration tests (downloads API server assets)
	KUBEBUILDER_ASSETS="$$(go tool setup-envtest use $(ENVTEST_K8S_VERSION) -p path)" \
		go test -tags=integration ./test/integration/... -v

.PHONY: lint
lint: ## Run golangci-lint (install: https://golangci-lint.run)
	$(GOLANGCI_LINT) run ./...

.PHONY: vulncheck
vulncheck: ## Scan dependencies for known vulnerabilities
	go tool govulncheck ./...

.PHONY: verify
verify: fmt-check vet test build ## Run the checks used by CI

.PHONY: generate
generate: ## Generate DeepCopy implementations
	go tool controller-gen object:headerFile="hack/boilerplate.go.txt" paths="./..."

.PHONY: manifests
manifests: generate ## Generate CRDs and RBAC, and sync Helm CRDs
	go tool controller-gen crd rbac:roleName=manager-role paths="./..." \
		output:crd:artifacts:config=config/crd/bases \
		output:rbac:artifacts:config=config/rbac
	cp config/crd/bases/*.yaml charts/quiesce/crds/

.PHONY: manifest-check
manifest-check: manifests ## Fail if generated manifests are stale
	@git diff --exit-code -- api config charts/quiesce/crds || \
		(echo "Generated manifests are stale. Run 'make manifests' and commit the result."; exit 1)

.PHONY: build
build: ## Build the manager binary
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/manager ./cmd

.PHONY: run
run: ## Run the controller against the current kubeconfig
	go run ./cmd --leader-elect=false

.PHONY: cover
cover: test ## Open the unit test coverage report
	go tool cover -html=cover.out

##@ Cluster

.PHONY: install
install: manifests ## Install CRDs into the current cluster
	go tool kustomize build config/crd | kubectl apply -f -

.PHONY: uninstall
uninstall: ## Remove CRDs from the current cluster
	go tool kustomize build config/crd | kubectl delete --ignore-not-found -f -

.PHONY: deploy
deploy: manifests ## Deploy the controller into the current cluster
	cd config/manager && go tool kustomize edit set image controller=$(IMG)
	go tool kustomize build config/default | kubectl apply -f -

.PHONY: undeploy
undeploy: ## Remove the controller from the current cluster
	go tool kustomize build config/default | kubectl delete --ignore-not-found -f -

.PHONY: sample
sample: ## Apply example resources
	kubectl apply -f config/samples/

##@ End-to-end

E2E_CLUSTER ?= quiesce
.PHONY: test-e2e
test-e2e: ## Run kind E2E tests with a real PDB (requires kind and Docker)
	kind create cluster --name $(E2E_CLUSTER) --config examples/kind-config.yaml
	@status=0; \
	docker build -t quiesce:dev . || status=1; \
	if [ $$status -eq 0 ]; then kind load docker-image quiesce:dev --name $(E2E_CLUSTER) || status=1; fi; \
	if [ $$status -eq 0 ]; then \
	  helm upgrade --install quiesce charts/quiesce --namespace quiesce-system --create-namespace \
	    --set image.repository=quiesce --set image.tag=dev --set replicaCount=1 --set nodeSelector.quiesce-test-role=controller \
	    --kube-context kind-$(E2E_CLUSTER) || status=1; \
	fi; \
	if [ $$status -eq 0 ]; then \
	  KUBECONTEXT=kind-$(E2E_CLUSTER) go test -tags=e2e ./test/e2e/... -v -timeout=20m || status=1; \
	fi; \
	if [ $$status -ne 0 ]; then \
	  for args in 'get nodes' 'get pods -A -o wide' 'get maintenanceruns -o yaml' 'logs -n quiesce-system deployment/quiesce --tail=30'; do \
	    kubectl --context kind-$(E2E_CLUSTER) $$args 2>&1 | tail -60 | tee -a "$${GITHUB_STEP_SUMMARY:-/dev/null}" || true; \
	  done; \
	fi; \
	kind delete cluster --name $(E2E_CLUSTER); \
	exit $$status

##@ Images and releases

.PHONY: docker-build
docker-build: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) -t $(IMG) .

.PHONY: docker-push
docker-push: ## Push the container image
	docker push $(IMG)

.PHONY: helm-lint
helm-lint: ## Lint the Helm chart
	helm lint charts/quiesce

.PHONY: helm-install
helm-install: ## Install the Helm chart
	helm upgrade --install quiesce charts/quiesce \
		--namespace quiesce-system --create-namespace \
		--set image.repository=$(shell echo $(IMG) | cut -d: -f1) \
		--set image.tag=$(shell echo $(IMG) | cut -d: -f2)

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf bin cover.out

.PHONY: version
version: ## Print the version that would be injected
	@echo $(VERSION) $(GIT_COMMIT) $(BUILD_DATE)
