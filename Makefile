GO ?= go
BIN := bin
# Display name only; see internal/brand.
TANDEMESH_PRODUCT_NAME ?= Tandemesh
LDFLAGS := -X github.com/OpenSlash/tandemesh/internal/brand.Name=$(TANDEMESH_PRODUCT_NAME)

.PHONY: build run agentd test vet web clean

build:
	mkdir -p $(BIN)
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/tandemesh-plane ./cmd/tandemesh-plane
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/tandemesh-agentd ./cmd/tandemesh-agentd
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/tandemesh ./cmd/tandemesh

run: build
	$(BIN)/tandemesh-plane

agentd: build
	$(BIN)/tandemesh-agentd -name dev-1

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

web:
	cd web && npm install && TANDEMESH_PRODUCT_NAME=$(TANDEMESH_PRODUCT_NAME) npm run build

clean:
	rm -rf $(BIN)
