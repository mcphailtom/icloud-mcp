.PHONY: build install test vet lint fmt check serve

build:
	go build ./cmd/icloud-mcp

install:
	go install ./cmd/icloud-mcp

test:
	go test ./...

vet:
	go vet ./...

lint: vet
	@files=$$(goimports -l .); \
	if [ -n "$$files" ]; then \
		echo "$$files"; \
		exit 1; \
	fi

fmt:
	goimports -w .

check: fmt vet test

serve:
	go run ./cmd/icloud-mcp serve
