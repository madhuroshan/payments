# Database migrations.

SERVICE ?= wallet
DB_URL ?= postgres://payments:payments@localhost:5432/${SERVICE}?sslmode=disable
MIGRATE ?= go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate
MIGRATE_ARGS = -path db/${SERVICE}/migrations -database "${DB_URL}"

.PHONY: generate vendor setup-local migrate-up migrate-down migrate-version migrate-new

generate:
	go tool sqlc generate

vendor: generate
	go mod vendor

setup-local: vendor

migrate-up:
	@${MIGRATE} ${MIGRATE_ARGS} up

migrate-down:
	@${MIGRATE} ${MIGRATE_ARGS} down 1

migrate-version:
	@${MIGRATE} ${MIGRATE_ARGS} version

migrate-new:
	@test -n "${NAME}" || (echo "usage: make migrate-new name=add_something" && exit 1)
	${MIGRATE} create -ext sql -dir db/${SERVICE}/migrations -seq ${NAME}