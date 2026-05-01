SHELL := /bin/bash

.PHONY: build test run tidy

build:
	go build ./...

test:
	go test ./...

run:
	go run ./cmd

tidy:
	go mod tidy
