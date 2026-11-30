.PHONY: generate test build linux

generate:
	go generate ./...

test:
	go test ./...

build:
	go build -o bin/timnl ./cmd/timnl

# For the server: one static binary, templates, CSS and font embedded
linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/timnl-linux-amd64 ./cmd/timnl
