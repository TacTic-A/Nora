package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("000088_abuse_blocker.go", up000088AbuseBlocker, emptyDown)
}

func up000088AbuseBlocker(ctx context.Context, tx *sql.Tx) error {
	return createTable(ctx, tx, activeDialect(), "abuse_blocker", `
CREATE TABLE abuse_blocker (
	id INTEGER NOT NULL PRIMARY KEY,
	data TEXT NOT NULL,
	updated_at VARCHAR(32) NULL
)`, `
CREATE TABLE abuse_blocker (
	id INT NOT NULL PRIMARY KEY,
	data LONGTEXT NOT NULL,
	updated_at VARCHAR(32) NULL
)`)
}
