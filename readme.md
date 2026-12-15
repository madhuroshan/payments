# Payments Backend Design

## Go development

The sqlc-generated Go package and Go module vendor directory are local build
artifacts and are not committed. Run `make setup-local` to generate the query
package and populate `vendor/`; `make generate` only regenerates sqlc output.
The pinned sqlc and golang-migrate tools are declared in `go.mod`; sqlc runs
via `go tool`, while migration commands use `go run` with the PostgreSQL driver
enabled. No tool binaries need to be checked into the repository.

Run `make migrate-up` to apply wallet migrations to the database configured by
`DB_URL`.