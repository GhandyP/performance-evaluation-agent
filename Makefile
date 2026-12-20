.PHONY: test lint build demo demo-json clean

test:
	go test -race -v ./...

lint:
	go vet ./...

build:
	go build -o bin/performance-evaluation-agent .

demo:
	go run . --demo

demo-json:
	go run . --demo --format json

clean:
	rm -rf bin coverage.out performance-evaluation-agent 56-performance-evaluation
