GOLANGCI_LINT_VERSION = v2.15.0
GOVULNCHECK_VERSION = v1.10.0

.PHONY: test test-integration lint fmt vuln ci tools

test:
	go test -race -cover ./...

test-integration:
	go test -race -tags=integration ./...

lint:
	golangci-lint run

fmt:
	golangci-lint fmt

vuln:
	govulncheck ./...

ci: lint vuln test test-integration

# golangci-lint is installed from the release binary, as its docs recommend,
# so the local build matches the one used in CI.
tools:
	curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b $$(go env GOPATH)/bin $(GOLANGCI_LINT_VERSION)
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
