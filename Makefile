.PHONY: dev-api dev-worker migrate-up migrate-down sqlc lint test test-integration

dev-api:
	air -c .air.toml

dev-worker:
	go run ./cmd/worker

migrate-up:
	goose -dir migrations postgres "$(DATABASE_URL)" up
	go run ./cmd/migrate up

migrate-down:
	goose -dir migrations postgres "$(DATABASE_URL)" down

sqlc:
	sqlc vet && sqlc generate

lint:
	golangci-lint run ./...

test:
	go test -race -count=1 ./...

test-integration:
	go test -race -tags=integration -count=1 ./...
