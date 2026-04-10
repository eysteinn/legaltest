.PHONY: dev-api dev-web build-api build-ingest build-web test-api

dev-api:
	cd services/api && go run ./cmd/api

dev-web:
	cd web && npm run dev

build-api:
	cd services/api && go build -o bin/api ./cmd/api

build-ingest:
	cd services/api && go build -o bin/ingest ./cmd/ingest

build-web:
	cd web && npm run build

test-api:
	cd services/api && go test ./...
