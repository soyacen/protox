# protoc plugins of grpc-go-adapter

GO            ?= go
PROTOC        ?= protoc
MODULE_PATH   := github.com/soyacen/grpc-go-adapter
BIN_DIR       := $(CURDIR)/bin
EXAMPLE_PROTO := examples/order/order.proto
EXAMPLE_OUT   := examples/order/orderpb
STATUS_PROTO_DIR := examples/status/status

PROTOC_ARGS := -I . \
	--go_out=. --go_opt=module=$(MODULE_PATH) \
	--go-grpc_out=. --go-grpc_opt=module=$(MODULE_PATH) \
	--adapter_out=. --adapter_opt=module=$(MODULE_PATH)

STATUS_PROTOC_ARGS := -I $(STATUS_PROTO_DIR) \
	-I status/proto \
	-I status/third_party \
	--go_out=$(STATUS_PROTO_DIR) --go_opt=paths=source_relative \
	--status_out=$(STATUS_PROTO_DIR) --status_opt=paths=source_relative

.PHONY: build test test-race cover vet fmt fmt-check example generate check-generated clean

build:
	$(GO) build ./...

test:
	$(GO) test ./...

# Run the test suite with the race detector.
test-race:
	$(GO) test -race -count=1 ./...

# Report the per-package test coverage.
cover:
	$(GO) test -cover -count=1 ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

# Fail when a tracked source file is not gofmt-clean.
fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "the following files are not gofmt-clean:"; echo "$$unformatted"; \
		echo "run 'make fmt'"; exit 1; \
	fi

example:
	$(GO) run ./examples/order

# Regenerate the example services. Requires protoc, protoc-gen-go,
# protoc-gen-go-grpc and protoc-gen-status on PATH.
generate:
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR) ./cmd/protoc-gen-adapter
	$(GO) build -o $(BIN_DIR) ./cmd/protoc-gen-status
	@PATH="$(BIN_DIR):$$PATH" $(PROTOC) $(PROTOC_ARGS) $(EXAMPLE_PROTO)
	@PATH="$(BIN_DIR):$$PATH" $(PROTOC) $(STATUS_PROTOC_ARGS) $(STATUS_PROTO_DIR)/*.proto
	$(GO) fmt ./...

# Fail when the committed examples are out of date, for example in CI.
check-generated:
	@tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	mkdir -p "$$tmp/bin" "$$tmp/$(STATUS_PROTO_DIR)"; \
	$(GO) build -o "$$tmp/bin" ./cmd/protoc-gen-adapter || exit 1; \
	$(GO) build -o "$$tmp/bin" ./cmd/protoc-gen-status || exit 1; \
	PATH="$$tmp/bin:$$PATH" $(PROTOC) -I . \
		--go_out="$$tmp" --go_opt=module=$(MODULE_PATH) \
		--go-grpc_out="$$tmp" --go-grpc_opt=module=$(MODULE_PATH) \
		--adapter_out="$$tmp" --adapter_opt=module=$(MODULE_PATH) \
		$(EXAMPLE_PROTO) || exit 1; \
	PATH="$$tmp/bin:$$PATH" $(PROTOC) -I $(STATUS_PROTO_DIR) -I status/proto -I status/third_party \
		--go_out="$$tmp/$(STATUS_PROTO_DIR)" --go_opt=paths=source_relative \
		--status_out="$$tmp/$(STATUS_PROTO_DIR)" --status_opt=paths=source_relative \
		$(STATUS_PROTO_DIR)/*.proto || exit 1; \
	diff -ru -x '*_test.go' $(EXAMPLE_OUT) "$$tmp/$(EXAMPLE_OUT)" || { \
		echo "generated files are out of date; run 'make generate'"; exit 1; }; \
	diff -ru -x '*.proto' -x '*.sh' $(STATUS_PROTO_DIR) "$$tmp/$(STATUS_PROTO_DIR)" || { \
		echo "generated status files are out of date; run 'make generate'"; exit 1; }; \
	echo "generated files are up to date"

clean:
	rm -rf $(BIN_DIR)
