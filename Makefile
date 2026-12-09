.PHONY: build test bench clean run

build:
	go build -o bin/samengine ./cmd/samengine

run:
	go run ./cmd/samengine $(ARGS)

test:
	go test ./... -v -count=1

bench:
	go test ./benchmarks/ -bench=. -benchmem -count=3

clean:
	rm -rf bin/

lint:
	go vet ./...
	gofmt -l -w .
