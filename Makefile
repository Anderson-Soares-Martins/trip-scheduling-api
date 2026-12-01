.PHONY: up down test test-unit lint golden

DOCKER_HOST_OR_CONTEXT = $${DOCKER_HOST:-$$(docker context inspect --format '{{.Endpoints.docker.Host}}' 2>/dev/null)}

up:
	docker compose up --build

down:
	docker compose down

test:
	DOCKER_HOST="$(DOCKER_HOST_OR_CONTEXT)" go test ./...

test-unit:
	go test -short ./...

golden:
	DOCKER_HOST="$(DOCKER_HOST_OR_CONTEXT)" go test ./internal/httpapi -run Golden -update

lint:
	go vet ./...
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "$$unformatted"; exit 1; fi
