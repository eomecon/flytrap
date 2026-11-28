.PHONY: gen test race vet fmt cover example

gen:
	xgo go ./...

test: gen
	go test ./...

race: gen
	go test -race ./...

vet: gen
	go vet ./...

cover: gen
	go test -cover ./market ./indicator ./resonance

fmt:
	xgo fmt ./...
	gofmt -w $(shell find . -name '*_test.go')

example: gen
	go run ./examples
