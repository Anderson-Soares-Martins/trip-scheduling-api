.PHONY: up down test test-unit lint

up:
	docker compose up --build

down:
	docker compose down

test:
	go test ./...

test-unit:
	go test -short ./...

lint:
	go vet ./...
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "$$unformatted"; exit 1; fi
