package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type column struct {
	kind       string
	nullable   bool
	precision  int64
	scale      int64
	defaultSQL string
}

// validateLegacy only adopts the schema shipped immediately before migrations.
// Checking columns, numeric precision, nullability, keys, and references rejects
// both the incompatible original project schema and incomplete manual upgrades.
func validateLegacy(ctx context.Context, tx *sql.Tx) error {
	expected := make(map[string]column)
	for _, table := range []string{"users", "products", "orders", "items"} {
		expected[table+".id"] = column{kind: "bigint", defaultSQL: "sequence"}
		expected[table+".created_at"] = column{kind: "timestamp with time zone", defaultSQL: "CURRENT_TIMESTAMP"}
		expected[table+".updated_at"] = column{kind: "timestamp with time zone", defaultSQL: "CURRENT_TIMESTAMP"}
		expected[table+".deleted_at"] = column{kind: "timestamp with time zone", nullable: true}
	}
	for _, name := range []string{"users.name", "users.password", "users.role", "products.name", "products.symbol"} {
		expected[name] = column{kind: "text"}
	}
	expected["products.symbol"] = column{kind: "text", defaultSQL: "''::text"}
	for _, name := range []string{"orders.owner_id", "items.order_id", "items.product_id"} {
		expected[name] = column{kind: "bigint"}
	}
	for _, name := range []string{"products.num_in_stock", "items.quantity"} {
		expected[name] = column{kind: "integer"}
	}
	expected["orders.cash"] = column{kind: "boolean", defaultSQL: "true"}
	for _, name := range []string{"products.price", "items.unit_price"} {
		expected[name] = column{kind: "numeric", precision: 12, scale: 2}
	}
	expected["orders.tax_rate"] = column{kind: "numeric", precision: 6, scale: 5}
	for _, name := range []string{"orders.subtotal", "orders.tax", "orders.total"} {
		expected[name] = column{kind: "numeric", precision: 16, scale: 2}
	}
	rows, err := tx.QueryContext(ctx, `SELECT table_name, column_name, data_type, is_nullable, numeric_precision, numeric_scale, column_default
		FROM information_schema.columns WHERE table_schema = current_schema()
		AND table_name IN ('users', 'products', 'orders', 'items') ORDER BY table_name, ordinal_position`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var table, name, kind, nullable string
		var precision, scale sql.NullInt64
		var defaultSQL sql.NullString
		if err := rows.Scan(&table, &name, &kind, &nullable, &precision, &scale, &defaultSQL); err != nil {
			rows.Close()
			return err
		}
		key := table + "." + name
		want, ok := expected[key]
		if !ok || kind != want.kind || (nullable == "YES") != want.nullable ||
			(want.kind == "numeric" && (!precision.Valid || !scale.Valid || precision.Int64 != want.precision || scale.Int64 != want.scale)) {
			rows.Close()
			return fmt.Errorf("column %s does not match the initial schema", key)
		}
		if want.defaultSQL == "sequence" {
			if !defaultSQL.Valid || !strings.HasPrefix(defaultSQL.String, "nextval(") {
				rows.Close()
				return fmt.Errorf("column %s is missing its ID sequence default", key)
			}
		} else if want.defaultSQL != "" && defaultSQL.String != want.defaultSQL {
			rows.Close()
			return fmt.Errorf("column %s does not have its initial default", key)
		}
		delete(expected, key)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(expected) != 0 {
		return fmt.Errorf("required initial-schema columns are missing")
	}

	// Use column identities rather than generated constraint names. A database
	// administrator may have renamed a constraint without changing its behavior.
	constraints := map[string]bool{}
	for _, table := range []string{"users", "products", "orders", "items"} {
		constraints[table+"|p|id"] = true
	}
	for _, key := range []string{
		"users|u|name", "items|u|order_id,product_id", "users|c|role",
		"products|c|price", "products|c|num_in_stock", "orders|c|tax_rate",
		"orders|c|subtotal", "orders|c|tax", "orders|c|total", "items|c|quantity", "items|c|unit_price",
		"orders|f|owner_id|users|id|r", "items|f|order_id|orders|id|c", "items|f|product_id|products|id|r",
	} {
		constraints[key] = true
	}
	// PostgreSQL deparses author whitespace and redundant parentheses for us.
	// Compare these baseline pg_get_expr(..., false) forms exactly: normalizing
	// SQL text ourselves could change literals, operators, or casts. Names may
	// differ, but unknown extra checks can reject otherwise valid application data.
	checks := map[string]string{
		"users|c|role":            `(role = ANY (ARRAY['admin'::text, 'employee'::text, 'customer'::text]))`,
		"products|c|price":        `(price > (0)::numeric)`,
		"products|c|num_in_stock": `(num_in_stock >= 0)`,
		"orders|c|tax_rate":       `((tax_rate >= (0)::numeric) AND (tax_rate <= (1)::numeric))`,
		"orders|c|subtotal":       `(subtotal >= (0)::numeric)`,
		"orders|c|tax":            `(tax >= (0)::numeric)`,
		"orders|c|total":          `(total >= (0)::numeric)`,
		"items|c|quantity":        `((quantity >= 1) AND (quantity <= 1000000))`,
		"items|c|unit_price":      `(unit_price > (0)::numeric)`,
	}
	rows, err = tx.QueryContext(ctx, `SELECT rel.relname, c.contype::text,
		COALESCE((SELECT string_agg(a.attname, ',' ORDER BY k.ordinality)
			FROM unnest(c.conkey) WITH ORDINALITY AS k(attnum, ordinality)
			JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum), ''),
		COALESCE(ref.relname, ''),
		COALESCE((SELECT string_agg(a.attname, ',' ORDER BY k.ordinality)
			FROM unnest(c.confkey) WITH ORDINALITY AS k(attnum, ordinality)
			JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.attnum), ''),
		c.confdeltype::text, c.convalidated,
		COALESCE(ref.relnamespace = rel.relnamespace, true),
		COALESCE(pg_get_expr(c.conbin, c.conrelid, false), '')
		FROM pg_constraint c JOIN pg_class rel ON rel.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = rel.relnamespace
		LEFT JOIN pg_class ref ON ref.oid = c.confrelid
		WHERE n.nspname = current_schema() AND rel.relname IN ('users', 'products', 'orders', 'items')`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var table, kind, names, reference, referenceNames, deletion, expression string
		var validated, sameSchema bool
		if err := rows.Scan(&table, &kind, &names, &reference, &referenceNames, &deletion, &validated, &sameSchema, &expression); err != nil {
			rows.Close()
			return err
		}
		key := strings.Join([]string{table, kind, names}, "|")
		if kind == "f" {
			key += "|" + strings.Join([]string{reference, referenceNames, deletion}, "|")
		}
		if kind == "c" {
			if expected, ok := checks[key]; !ok || expression != expected {
				rows.Close()
				return fmt.Errorf("CHECK predicate on %s does not match the initial schema", table)
			}
		}
		if validated && sameSchema {
			delete(constraints, key)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(constraints) != 0 {
		return fmt.Errorf("required primary, unique, check, or foreign-key constraints are missing")
	}
	return nil
}
