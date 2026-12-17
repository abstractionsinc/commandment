.DEFAULT_GOAL := help

# Use the declared minimum Go release for reproducible development gates.
# A deliberate toolchain experiment can override this on the make command line.
export GOTOOLCHAIN := go$(shell sed -n 's/^go //p' go.mod)

PACKAGE ?=
OWNERS := cli clitest clibench shelltest
ifneq ($(PACKAGE),)
ifneq ($(words $(PACKAGE)),1)
$(error PACKAGE must name one of $(OWNERS))
endif
ifeq ($(filter $(OWNERS),$(PACKAGE)),)
$(error PACKAGE must name one of $(OWNERS))
endif
endif
PACKAGE_DIR := $(if $(PACKAGE),./$(PACKAGE),.)
PACKAGE_PATTERN := $(PACKAGE_DIR)/...
COVERAGE_OWNERS := $(if $(PACKAGE),$(PACKAGE),$(OWNERS))

GOLANGCI_LINT := go tool -modfile=tools.mod golangci-lint
LINT_REVIEW_LINTERS := cyclop,funlen,gocognit,maintidx
COMPLETION_TEST_TIMEOUT ?= 5m
TEST_PARALLEL ?= 12
TEST_TIMEOUT ?= 30m
TEST_FLAGS := -count=1 -p=1 -parallel=$(TEST_PARALLEL) -timeout=$(TEST_TIMEOUT)
RELEASE_REMOTE ?= upstream

.PHONY: help
help:
	@echo Commandment development targets
	@echo fmt - format Go source, optionally PACKAGE=owner
	@echo lint - run the authoritative lint gate, optionally PACKAGE=owner
	@echo lint-review - run non-gating review linters, optionally PACKAGE=owner
	@echo vet - run Go vet, optionally PACKAGE=owner
	@echo test - run the complete ordinary test suite, optionally PACKAGE=owner
	@echo test-coverage - report owner-scoped coverage, optionally PACKAGE=owner
	@echo test-race - run the race campaign, optionally PACKAGE=owner
	@echo verify PACKAGE=owner - run focused quality, test, race and coverage gates
	@echo check-clitest-snapshot - verify generated clitest structural snapshots are current
	@echo bench-cli - screen the permanent CLI benchmark suite
	@echo tidy - tidy the main and tooling modules
	@echo prepare-shell-runtimes - prepare repository-managed shell runtimes
	@echo test-cli-shell-completion - run real-shell completion integration tests
	@echo Owners: $(OWNERS)
	@echo Ordinary, race and coverage options: TEST_PARALLEL=$(TEST_PARALLEL) TEST_TIMEOUT=$(TEST_TIMEOUT)
	@echo prepare-release VERSION=vX.Y.Z - validate a release, run required quality checks and create a local annotated tag
	@echo publish-release VERSION=vX.Y.Z - publish the verified main commit as a tag and GitHub Release
	@echo verify-release VERSION=vX.Y.Z - inspect the published tag, GitHub Release, and public Go module

.PHONY: fmt lint lint-review vet verify
fmt:
	$(GOLANGCI_LINT) fmt $(PACKAGE_DIR)

lint:
	$(GOLANGCI_LINT) config verify
	$(GOLANGCI_LINT) fmt --diff $(PACKAGE_DIR)
	$(GOLANGCI_LINT) run $(PACKAGE_PATTERN)

lint-review:
	$(GOLANGCI_LINT) config verify
	$(GOLANGCI_LINT) run --enable-only=$(LINT_REVIEW_LINTERS) --issues-exit-code=0 $(PACKAGE_PATTERN)

vet:
	go vet $(PACKAGE_PATTERN)

# Recursive invocations are sequential even when the caller uses make -j.
# Formatting changes remain explicit; lint checks formatting without mutation.
verify:
ifeq ($(PACKAGE),)
	$(error verify requires PACKAGE=<owner> ($(OWNERS)))
else
	$(MAKE) lint
	$(MAKE) vet
	$(MAKE) test
	$(MAKE) test-race
	$(MAKE) test-coverage
ifeq ($(PACKAGE),clitest)
	$(MAKE) check-clitest-snapshot
endif
ifneq ($(filter cli shelltest,$(PACKAGE)),)
	$(MAKE) prepare-shell-runtimes
	$(MAKE) test-cli-shell-completion CASE=
endif
endif

.PHONY: test test-coverage test-race check-clitest-snapshot
# Bound package concurrency and parallel test admission across all owners.
# Use a common deadline that accommodates native editor tests.
test: private TEST_RACE :=
test-race: private TEST_RACE := -race
test test-race:
	go test $(TEST_FLAGS) $(TEST_RACE) $(PACKAGE_PATTERN)

test-coverage: SHELL := /bin/sh
test-coverage:
	@set -eu; coverage_dir="$$(mktemp -d "$${TMPDIR:-/tmp}/commandment-coverage.XXXXXX")"; \
	trap 'rm -rf -- "$${coverage_dir}"' 0; \
	for owner in $(COVERAGE_OWNERS); do \
		go test $(TEST_FLAGS) -covermode=set -coverpkg="./$$owner" -coverprofile="$${coverage_dir}/$$owner.out" "./$$owner/..."; \
		printf '\n%s\n' "$$owner"; \
		go tool cover -func="$${coverage_dir}/$$owner.out"; \
	done

check-clitest-snapshot:
	cd clitest && go run -modfile=../tools.mod snapshotgen.go -check

.PHONY: bench-cli
bench-cli:
	go test -run="^$$" -bench=. -benchmem -benchtime=50ms -count=3 ./cli/test/benchmark

.PHONY: tidy
tidy:
	go mod tidy
	go mod tidy -modfile=tools.mod

.PHONY: prepare-shell-runtimes test-cli-shell-completion
prepare-shell-runtimes: GOHOSTOS = $(shell go env GOHOSTOS)
prepare-shell-runtimes:
	@$(if $(filter windows,$(GOHOSTOS)),echo No repository-managed shell runtimes are required on Windows.,GOHOSTOS=$(GOHOSTOS) ./scripts/shells/prepare-runtimes.sh)

test-cli-shell-completion:
	go test -count=1 -timeout=$(COMPLETION_TEST_TIMEOUT) ./cli/test/integration/completion -args -integration $(if $(CASE),-case=$(CASE))

.PHONY: prepare-release publish-release verify-release
prepare-release publish-release verify-release: GOTOOLCHAIN := local

prepare-release:
	@VERSION="$(VERSION)" RELEASE_REMOTE="$(RELEASE_REMOTE)" ./scripts/release.sh prepare

publish-release:
	@VERSION="$(VERSION)" RELEASE_REMOTE="$(RELEASE_REMOTE)" ./scripts/release.sh publish

verify-release:
	@VERSION="$(VERSION)" RELEASE_REMOTE="$(RELEASE_REMOTE)" ./scripts/release.sh verify
