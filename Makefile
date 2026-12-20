.PHONY: test lint build demo demo-json clean

test:
	go test -race ./...

lint:
	go vet ./...

build:
	go build ./...

demo:
	go run . --demo

demo-json:
	go run . --demo --format json

clean:
	rm -f performance-evaluation-agent 56-performance-evaluation coverage.out
