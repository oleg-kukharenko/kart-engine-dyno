# db

Schema and migrations (golang-migrate, SQL up/down). Postgres 16 + TimescaleDB + pgvector.
`migrate -path db/migrations -database $DATABASE_URL up`
