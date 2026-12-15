-include .env
export

GOOSE     := go run github.com/pressly/goose/v3/cmd/goose
DB_URL    := postgres://$(DB_USERNAME):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_DATABASE)?sslmode=$(DB_SSLMODE)
GOOSE_ENV := GOOSE_DRIVER=postgres GOOSE_DBSTRING='$(DB_URL)' GOOSE_MIGRATION_DIR=migrations

.PHONY: run build test migrate-up migrate-down migrate-status migrate-reset migrate-create

run:
	go run ./cmd/api

build:
	go build -o go-backend ./cmd/api

test:
	go test ./... -count=1

migrate-up:
	$(GOOSE_ENV) $(GOOSE) up

migrate-down:
	$(GOOSE_ENV) $(GOOSE) down

migrate-status:
	$(GOOSE_ENV) $(GOOSE) status

migrate-reset:
	$(GOOSE_ENV) $(GOOSE) down-to 0
	$(GOOSE_ENV) $(GOOSE) up

# make migrate-create name=nama_migrasi
migrate-create:
	$(GOOSE_ENV) $(GOOSE) create $(name) sql
