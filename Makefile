.PHONY: bootstrap clean test test-fast test-report fuzz-smoke deadcode lint bench test-with-coverage view-coverage fmt check

# Pinned tool versions. Keep in sync with GOLANGCI_LINT_VERSION in
# .github/workflows/ci.yml and the installs in .github/workflows/release.yml.
GOLANGCI_LINT_VERSION ?= v2.12.2
GOIMPORTS_VERSION ?= v0.35.0
DEADCODE_VERSION ?= v0.35.0
FUZZTIME ?= 10s

# Find all Go files
files := $(shell find . -name "*.go" | grep -v vendor)

# Default target
all: fmt test lint

# Install development tools
bootstrap:
	go install -v golang.org/x/tools/cmd/goimports@$(GOIMPORTS_VERSION)
	go install -v github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# Format code
fmt:
	goimports -local github.com/irfndi/goflux -w $(files)
	go fmt ./...

# Clean and format
clean: fmt

# Run tests
test:
	go test -v ./...

# Fast gate: short mode plus the count/runtime report CI uses
# (scripts/test-report.sh). Few tests gate on testing.Short() yet, so
# this is close to `test` today and tightens as long tests adopt -short.
test-fast:
	./scripts/test-report.sh -short

# Full suite with the count/runtime report, without -race.
test-report:
	./scripts/test-report.sh

# Fuzz smoke: short -fuzztime run per FuzzXxx target. Prints a notice
# and exits 0 until the first fuzzer lands (scripts/fuzz-smoke.sh).
fuzz-smoke:
	FUZZTIME=$(FUZZTIME) ./scripts/fuzz-smoke.sh

# Dead-code check (golang.org/x/tools/cmd/deadcode). Guarded: when the
# tool is absent, print the pinned install command and exit 0 so this
# is safe in minimal environments. This is a library (no main package),
# so -test makes the test binaries the reachability roots; findings
# are informational (exported API unused by tests is reported, and the
# tool exits 0). golangci-lint's `unused` linter covers unexported
# dead code in CI.
deadcode:
	@if command -v deadcode >/dev/null 2>&1; then \
		deadcode -test ./...; \
	else \
		echo "deadcode: not installed; skipping. Pinned install: go install golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION)"; \
	fi

# Run linting with golangci-lint
lint:
	@if ! command -v golangci-lint >/dev/null 2>&1; then \
		echo "lint: golangci-lint not found; pinned install: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) (or: make bootstrap)"; \
		exit 1; \
	fi
	golangci-lint run ./...

# Run benchmarks
bench: clean
	go test -bench=. -benchmem ./...

# Run tests with coverage
test-with-coverage:
	go test -race -cover -covermode=atomic -coverprofile=coverage.txt ./...

# View coverage in browser
view-coverage: test-with-coverage
	go tool cover -html=coverage.txt

# Check if code is ready for commit
check: fmt test lint
	@echo "All checks passed!"

# Build examples
build-examples:
	go build -v ./example/...

# Tidy dependencies
tidy:
	go mod tidy

# Update dependencies
update-deps:
	go get -u ./...
	go mod tidy

# Verify dependencies
verify:
	go mod verify

# Generate (if needed in future)
generate:
	go generate ./...

# Help target
help:
	@echo "Available targets:"
	@echo "  all              - Format, test, and lint (default)"
	@echo "  bootstrap        - Install development tools"
	@echo "  fmt              - Format code with goimports"
	@echo "  test             - Run all tests"
	@echo "  test-fast        - Short-mode tests with count/runtime report"
	@echo "  test-report      - Full tests with count/runtime report"
	@echo "  fuzz-smoke       - Short fuzz run per FuzzXxx target (FUZZTIME=$(FUZZTIME))"
	@echo "  deadcode         - Dead-code check (guarded; no-op if tool absent)"
	@echo "  lint             - Run golangci-lint"
	@echo "  bench            - Run benchmarks"
	@echo "  test-with-coverage - Run tests with coverage report"
	@echo "  view-coverage    - View coverage report in browser"
	@echo "  check            - Run all checks (fmt, test, lint)"
	@echo "  tidy             - Tidy go.mod"
	@echo "  update-deps      - Update all dependencies"
	@echo "  verify           - Verify dependencies"
	@echo "  help             - Show this help"
