package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("000080_template_defaults.go", up000080TemplateDefaults, emptyDown)
}

func up000080TemplateDefaults(ctx context.Context, tx *sql.Tx) error {
	return addColumn(ctx, tx, activeDialect(), "subscription_settings", "template_defaults", "TEXT NULL", "")
}
