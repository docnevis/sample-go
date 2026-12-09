BINARY := bin/notes
PACKAGE := ./cmd/notes

.PHONY: all build test race cover vet fmt run clean

all: vet test build

build:
	go build -o $(BINARY) $(PACKAGE)

test:
	go test ./...

race:
	go test -race ./...

cover:
	mkdir -p bin
	go test -coverprofile=bin/coverage.out ./...
	go tool cover -func=bin/coverage.out

vet:
	go vet ./...

fmt:
	gofmt -w .

run: build
	./$(BINARY) -data notes.json

clean:
	rm -rf bin
