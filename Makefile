.PHONY: up down restart status logs build test test-integration test-fuzz test-e2e lint format generate migrate seed migration-status compose-config

up:
	docker compose up --build -d --wait

down:
	docker compose down --remove-orphans

restart: down up

status:
	docker compose ps -a

logs:
	docker compose logs -f --tail=200

build:
	cd backend && go build ./...
	cd frontend && npm run build
	docker compose build

test:
	cd backend && go test -coverprofile=coverage.out ./...
	cd frontend && npm run test:coverage

test-integration:
	cd backend && go test -tags=integration ./...

test-fuzz:
	cd backend && go test ./internal/projectlib -run='^$$' -fuzz='^FuzzParseZIPNeverReturnsUnsafeManifest$$' -fuzztime=10s

test-e2e:
	cd frontend && npm run test:e2e

lint:
	cd backend && go vet ./...
	cd backend && go tool staticcheck ./...
	cd backend && go tool govulncheck ./...
	cd frontend && npm run lint

format:
	cd backend && gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

generate:
	cd backend && go tool sqlc generate

migrate:
	docker compose run --rm platform-migrator /usr/local/bin/migrate up

seed:
	docker compose run --rm platform-content-seed

migration-status:
	docker compose run --rm platform-migrator /usr/local/bin/migrate status

compose-config:
	docker compose config --quiet
	docker compose -f docker-compose.yml -f docker-compose.e2e.yml config --quiet
