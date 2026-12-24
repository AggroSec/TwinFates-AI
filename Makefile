# load .env so make commands can use your env vars
include .env
export

run:
	-go run main.go

build: web-build
	go build -o bin/server main.go

# web client (served by the Go server at /app/)
web-install:
	cd web && npm ci

web-build:
	cd web && npm run build

# hot-reload dev server on :5173, proxying the API to the Go server on :8080
web-dev:
	cd web && npm run dev

web-test:
	cd web && npm test

migrate-up:
	goose -dir sql/schema postgres "$(DB_URL)" up

migrate-down:
	goose -dir sql/schema postgres "$(DB_URL)" down

migrate-status:
	goose -dir sql/schema postgres "$(DB_URL)" status

generate:
	sqlc generate

test:
	go test ./...

dbcon:
	psql $(DB_URL)

run-log:
	-go run main.go 2>&1 | tee logs/server.log