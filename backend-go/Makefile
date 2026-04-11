.PHONY: build run-tui run-ws clean

build:
	go build -o bin/tui cmd/tui/main.go
	go build -o bin/wsserver cmd/wsserver/main.go

run-tui: build
	./bin/tui

run-ws: build
	./bin/wsserver -p 8080

clean:
	rm -rf bin/

test:
	go test ./...

install-deps:
	go mod download
	go mod tidy
