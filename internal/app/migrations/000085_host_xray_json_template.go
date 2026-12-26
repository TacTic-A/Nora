package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("000085_host_xray_json_template.go", up000085HostXrayJSONTemplate, emptyDown)
}

func up000085HostXrayJSONTemplate(ctx context.Context, tx *sql.Tx) error {
	dialect := activeDialect()
	// Earlier builds used version 83 or 84 for host templates, so Goose may
	// skip the upstream migration with the same version.
	hasTemplate, err := HasColumn(ctx, tx, dialect, "hosts", "xray_json_template")
	if err != nil {
		return err
	}
	if !hasTemplate {
		return addColumn(ctx, tx, dialect, "hosts", "xray_json_template", "TEXT NULL", "JSON NULL")
	}
	// Replaying 83 could undo later edits to the client routing rules.
	hasFormat, err := HasColumn(ctx, tx, dialect, "subscription_settings", "xray_json_format")
	if err != nil {
		return err
	}
	if !hasFormat {
		if err := up000083XrayJSONFormat(ctx, tx); err != nil {
			return err
		}
	}
	// Version 84 creates only missing tables and indexes.
	return up000084ServiceCompositeHosts(ctx, tx)
}
