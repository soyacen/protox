# protoc-gen-go-grpc-adapter

GO            ?= go
PROTOC        ?= protoc
MODULE_PATH   := github.com/soyacen/grpc-go-adapter
BIN_DIR       := $(CURDIR)/bin
EXAMPLE_PROTO := examples/order/order.proto
EXAMPLE_OUT   := examples/order/orderpb

PROTOC_ARGS := -I . \
	--go_out=. --go_opt=module=$(MODULE_PATH) \
	--go-grpc_out=. --go-grpc_opt=module=$(MODULE_PATH) \
	--go-grpc-adapter_out=. --go-grpc-adapter_opt=module=$(MODULE_PATH)

.PHONY: build test vet fmt example generate check-generated clean

build:
	$(GO) build ./...

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

example:
	$(GO) run ./examples/order

# Regenerate the example service. Requires protoc, protoc-gen-go and
# protoc-gen-go-grpc on PATH.
generate:
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR) ./cmd/protoc-gen-go-grpc-adapter
	@PATH="$(BIN_DIR):$$PATH" $(PROTOC) $(PROTOC_ARGS) $(EXAMPLE_PROTO)
	$(GO) fmt ./...

# Fail when the committed example is out of date, for example in CI.
check-generated:
	@tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
	mkdir -p "$$tmp/bin"; \
	$(GO) build -o "$$tmp/bin" ./cmd/protoc-gen-go-grpc-adapter || exit 1; \
	PATH="$$tmp/bin:$$PATH" $(PROTOC) -I . \
		--go_out="$$tmp" --go_opt=module=$(MODULE_PATH) \
		--go-grpc_out="$$tmp" --go-grpc_opt=module=$(MODULE_PATH) \
		--go-grpc-adapter_out="$$tmp" --go-grpc-adapter_opt=module=$(MODULE_PATH) \
		$(EXAMPLE_PROTO) || exit 1; \
	diff -ru -x '*_test.go' $(EXAMPLE_OUT) "$$tmp/$(EXAMPLE_OUT)" || { \
		echo "generated files are out of date; run 'make generate'"; exit 1; }; \
	echo "generated files are up to date"

clean:
	rm -rf $(BIN_DIR)
