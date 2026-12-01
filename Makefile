BINARY := muiq
PKGS := ./...
COVERAGE := 85

.PHONY: build test bench fuzz fmt lint cover coverage clean

build:
	go build -o bin/$(BINARY) ./cmd/$(BINARY)

test:
	go test ./...

fmt:
	gofmt -l -w .

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:" && gofmt -l . && exit 1)

cover:
	go test -coverpkg=./... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

coverage: cover
	@total=$$(go tool cover -func=coverage.out | tail -1 | awk '{print int($$3)}'); \
	echo "coverage: $$total% (target $(COVERAGE)%)"; \
	if [ "$$total" -lt "$(COVERAGE)" ]; then exit 1; fi

bench:
	go test -bench=. -benchmem ./...

fuzz:
	go test -run='^$$' -fuzz=FuzzFullPipeline -fuzztime=15s ./internal/fuzz/

clean:
	rm -rf bin coverage.out
