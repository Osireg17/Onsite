MIGRATIONS_DIR := migrations

.PHONY: migrate-up migrate-down migrate-create generate check-generated hooks

migrate-up:
	migrate -database "$(DATABASE_URL)" -path $(MIGRATIONS_DIR) up

migrate-down:
	migrate -database "$(DATABASE_URL)" -path $(MIGRATIONS_DIR) down 1

migrate-create:
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

generate:
	cd server && go run ./cmd/openapi -o ../openapi.yaml -admin-o ../openapi-admin.yaml
	cd web && yarn generate:api

check-generated:
	./scripts/check-generated.sh

hooks:
	git config core.hooksPath .githooks
