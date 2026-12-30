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
	@files=$$(go tool goimports -l .) || exit $$?; \
	if [ -n "$$files" ]; then \
		printf '%s\n' "$$files"; \
		exit 1; \
	fi

fmt:
	go tool goimports -w .

check: fmt vet test

serve:
	go run ./cmd/icloud-mcp serve
