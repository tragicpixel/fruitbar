package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// selectMigrationSchema checks relation resolution before accessing the ledger.
// Otherwise an empty leading schema could receive fresh seed tables that hide
// existing application data later in search_path, including its migration history.
func selectMigrationSchema(ctx context.Context, tx *sql.Tx) error {
	var target sql.NullString
	var temporary bool
	if err := tx.QueryRowContext(ctx, `SELECT current_schema(), EXISTS (
		SELECT 1 FROM pg_catalog.pg_namespace
		WHERE nspname = current_schema() AND oid = pg_catalog.pg_my_temp_schema()
	)`).Scan(&target, &temporary); err != nil {
		return fmt.Errorf("inspect migration search_path: %w", err)
	}
	if !target.Valid || target.String == "" || temporary {
		return fmt.Errorf("migration search_path must start with a non-temporary schema")
	}
	var relation, schema, persistence string
	err := tx.QueryRowContext(ctx, `SELECT names.name, n.nspname, c.relpersistence::text
		FROM (VALUES ('users'), ('products'), ('orders'), ('items'), ('order_creations'), ('schema_migrations')) AS names(name)
		JOIN pg_catalog.pg_class c ON c.oid = pg_catalog.to_regclass(names.name)
			OR (c.relnamespace = pg_catalog.pg_my_temp_schema() AND c.relname = names.name)
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname <> $1 OR c.relpersistence = 't'
		ORDER BY names.name LIMIT 1`, target.String).Scan(&relation, &schema, &persistence)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("inspect visible Fruitbar relations: %w", err)
	}
	if err == nil {
		if persistence == "t" {
			return fmt.Errorf("migration search_path cannot contain temporary Fruitbar relation %s; remove temporary shadows before migrating", relation)
		}
		return fmt.Errorf("migration search_path resolves %s in schema %q instead of target schema %q; select the existing Fruitbar schema explicitly before migrating", relation, schema, target.String)
	}
	// Pin all following ledger queries, schema checks, and migration SQL to the
	// validated target. Keep pg_temp explicitly last: omitting it would make it
	// implicitly first, exposing temp relations that were hidden before pinning.
	// set_config is transaction-local, so pooled sessions retain their original
	// search_path after either commit or rollback.
	quoted := `"` + strings.ReplaceAll(target.String, `"`, `""`) + `", pg_temp`
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.set_config('search_path', $1, true)", quoted); err != nil {
		return fmt.Errorf("select migration schema: %w", err)
	}
	return nil
}
