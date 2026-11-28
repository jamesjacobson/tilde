.PHONY: build test lint bootstrap-test snapshot

build:
	CGO_ENABLED=0 go build -trimpath -o tilde .

test:
	go vet ./...
	go test ./...

lint:
	test -z "$$(gofmt -l .)"
	shellcheck install.sh scripts/*.sh
	markdownlint-cli2 "**/*.md"
	actionlint

# Needs docker. Runs install.sh in a fresh Debian container.
bootstrap-test:
	sh scripts/bootstrap-test.sh

# Needs goreleaser.
snapshot:
	goreleaser release --snapshot --clean
