.PHONY: run build test tidy fmt vet

run:
	go run ./cmd/api

build:
	go build -o bin/yotzen-api.exe ./cmd/api

test:
	go test ./...

tidy:
	go mod tidy

fmt:
	go fmt ./...

vet:
	go vet ./...
