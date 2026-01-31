# protoc plugins of protox

GO            ?= go
PROTOC        ?= protoc
MODULE_PATH   := github.com/soyacen/protox
BIN_DIR       := $(CURDIR)/bin
EXAMPLE_PROTO := examples/order/order.proto
EXAMPLE_OUT   := examples/order/orderpb
STATUS_PROTO_DIR := examples/status/status
PROTO_DIR     := proto/protox/status
PROTO_OUT     ?= .

PROTOC_ARGS := -I . \
	--go_out=. --go_opt=module=$(MODULE_PATH) \
	--go-grpc_out=. --go-grpc_opt=module=$(MODULE_PATH) \
	--adapter_out=. --adapter_opt=module=$(MODULE_PATH)

STATUS_PROTOC_ARGS := -I $(STATUS_PROTO_DIR) \
	-I proto \
	-I third_party \
	--go_out=$(STATUS_PROTO_DIR) --go_opt=paths=source_relative \
	--status_out=$(STATUS_PROTO_DIR) --status_opt=paths=source_relative

PROTO_ARGS := -I proto \
	-I third_party \
	--go_out=$(PROTO_OUT) --go_opt=module=$(MODULE_PATH)

.PHONY: build test test-race cover vet fmt fmt-check example generate generate-proto check-generated clean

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

# Regenerate the bundled proto artifacts. protoc-gen-go is built from the protobuf
# version pinned in go.mod, so the output cannot drift with the protoc-gen-go
# binary installed on PATH. Override PROTO_OUT to redirect the artifacts.
generate-proto:
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR) google.golang.org/protobuf/cmd/protoc-gen-go
	@PATH="$(BIN_DIR):$$PATH" $(PROTOC) $(PROTO_ARGS) $(PROTO_DIR)/*.proto

# Regenerate the example services and the bundled proto artifacts. Requires protoc,
# protoc-gen-go-grpc and protoc-gen-status on PATH; protoc-gen-go comes from go.mod.
generate: generate-proto
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR) ./cmd/protoc-gen-adapter
	$(GO) build -o $(BIN_DIR) ./cmd/protoc-gen-status
	@PATH="$(BIN_DIR):$$PATH" $(PROTOC) $(PROTOC_ARGS) $(EXAMPLE_PROTO)
	@PATH="$(BIN_DIR):$$PATH" $(PROTOC) $(STATUS_PROTOC_ARGS) $(STATUS_PROTO_DIR)/*.proto
	$(GO) fmt ./...

# Fail when the committed examples and proto artifacts are out of date, for example in CI.
check-generated:
	@tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	mkdir -p "$$tmp/bin" "$$tmp/$(STATUS_PROTO_DIR)" "$$tmp/$(PROTO_DIR)"; \
	$(GO) build -o "$$tmp/bin" ./cmd/protoc-gen-adapter || exit 1; \
	$(GO) build -o "$$tmp/bin" ./cmd/protoc-gen-status || exit 1; \
	$(GO) build -o "$$tmp/bin" google.golang.org/protobuf/cmd/protoc-gen-go || exit 1; \
	PATH="$$tmp/bin:$$PATH" $(PROTOC) -I . \
		--go_out="$$tmp" --go_opt=module=$(MODULE_PATH) \
		--go-grpc_out="$$tmp" --go-grpc_opt=module=$(MODULE_PATH) \
		--adapter_out="$$tmp" --adapter_opt=module=$(MODULE_PATH) \
		$(EXAMPLE_PROTO) || exit 1; \
	PATH="$$tmp/bin:$$PATH" $(PROTOC) -I $(STATUS_PROTO_DIR) -I proto -I third_party \
		--go_out="$$tmp/$(STATUS_PROTO_DIR)" --go_opt=paths=source_relative \
		--status_out="$$tmp/$(STATUS_PROTO_DIR)" --status_opt=paths=source_relative \
		$(STATUS_PROTO_DIR)/*.proto || exit 1; \
	diff -ru -x '*_test.go' $(EXAMPLE_OUT) "$$tmp/$(EXAMPLE_OUT)" || { \
		echo "generated files are out of date; run 'make generate'"; exit 1; }; \
	diff -ru -x '*.proto' -x '*.sh' $(STATUS_PROTO_DIR) "$$tmp/$(STATUS_PROTO_DIR)" || { \
		echo "generated status files are out of date; run 'make generate'"; exit 1; }; \
	cp -R $(PROTO_DIR)/. "$$tmp/$(PROTO_DIR)/"; \
	$(MAKE) --no-print-directory generate-proto PROTO_OUT="$$tmp" BIN_DIR="$$tmp/bin" || exit 1; \
	diff -ru $(PROTO_DIR) "$$tmp/$(PROTO_DIR)" || { \
		echo "generated proto files are out of date; run 'make generate'"; exit 1; }; \
	echo "generated files are up to date"

clean:
	rm -rf $(BIN_DIR)
