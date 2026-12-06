# Contract between agents / CI and your stack. Agents only ever need `make verify`.
# Recipes use the "target: ; cmd" form so no tab characters are needed.

.PHONY: fmt-check lint typecheck test build verify

fmt-check: ; test -z "$$(gofmt -l .)"
lint:      ; golangci-lint run ./... || go vet ./...
typecheck: ; go vet ./...
test:      ; go test -race -cover -skip 'TestCursorAgent_3Instance_Integration|TestTUI_LiveCursorAgent_Integration|TestRetro_LiveCursorAgent_SelfImprovementLoop' ./...
build:     ; go build -o factory ./cmd/factory

verify: fmt-check lint typecheck test build
