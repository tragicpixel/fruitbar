package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRejectChangedAndExtraLegacyChecks(t *testing.T) {
	for name, change := range map[string]string{
		"changed stock predicate": `ALTER TABLE products DROP CONSTRAINT products_num_in_stock_check;
			ALTER TABLE products ADD CONSTRAINT products_num_in_stock_check CHECK (num_in_stock > 0)`,
		"additional restrictive stock check": `ALTER TABLE products ADD CONSTRAINT extra_stock_check CHECK (num_in_stock > 0)`,
		"additional name check":              `ALTER TABLE products ADD CONSTRAINT extra_name_check CHECK (name <> 'forbidden name')`,
		"changed role literal": `ALTER TABLE users DROP CONSTRAINT users_role_check;
			ALTER TABLE users ADD CHECK (role IN ('admin', 'employee', 'customer', 'ad min'))`,
	} {
		t.Run(name, func(t *testing.T) {
			db := legacyDB(t)
			execSQL(t, db, change)
			before := snapshot(t, db)
			if err := Up(context.Background(), db); err == nil {
				t.Error("adopted a legacy schema with incompatible CHECK predicates")
			}
			assertNoHistory(t, db)
			assertNoVersionColumns(t, db)
			if !reflect.DeepEqual(before, snapshot(t, db)) {
				t.Fatal("rejecting incompatible checks changed rows or sequences")
			}
		})
	}
}

func TestAdoptRenamedAndReformattedLegacyChecks(t *testing.T) {
	db := legacyDB(t)
	execSQL(t, db, `ALTER TABLE users RENAME CONSTRAINT users_role_check TO renamed_role_check;
		ALTER TABLE products DROP CONSTRAINT products_num_in_stock_check;
		ALTER TABLE products ADD CONSTRAINT renamed_stock_check CHECK (
			(num_in_stock) >= ( 0 )
		)`)
	before := snapshot(t, db, "version", "auth_version")
	runMigrations(t, db)
	assertVersions(t, db)
	assertInitialAuthVersions(t, db)
	if !reflect.DeepEqual(before, snapshot(t, db, "version", "auth_version")) {
		t.Fatal("adopting renamed equivalent checks changed rows or sequences")
	}
	execSQL(t, db, "UPDATE products SET num_in_stock=0 WHERE id=1")
}

func assertNoVersionColumns(t *testing.T, db *sql.DB) {
	t.Helper()
	if got := scalar(t, db, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema=current_schema() AND table_name IN ('users','products','orders') AND column_name='version'`); got != 0 {
		t.Fatalf("rejected migration left %d version columns behind", got)
	}
}

func additionalSchema(t *testing.T, db *sql.DB) string {
	t.Helper()
	schema := fmt.Sprintf("fruitbar_migrate_extra_%d", time.Now().UnixNano())
	execSQL(t, db, "CREATE SCHEMA "+schema)
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	return schema
}

func currentSchema(t *testing.T, db *sql.DB) string {
	t.Helper()
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

func TestRejectFruitbarRelationsInFallbackSchema(t *testing.T) {
	for _, state := range []string{"legacy", "versioned", "partial target"} {
		t.Run(state, func(t *testing.T) {
			db := legacyDB(t)
			original := currentSchema(t, db)
			execSQL(t, db, "UPDATE products SET name='Existing data must stay visible' WHERE id=1")
			if state == "versioned" {
				runMigrations(t, db)
			}
			before := snapshot(t, db)
			target := additionalSchema(t, db)
			var targetTables int64
			if state == "partial target" {
				execSQL(t, db, "CREATE TABLE "+target+".users(id BIGINT PRIMARY KEY)")
				targetTables = 1
			}
			execSQL(t, db, "SET search_path TO "+target+","+original)
			err := Up(context.Background(), db)
			if err == nil || !strings.Contains(err.Error(), "search_path") {
				t.Errorf("expected a clear search_path rejection, got %v", err)
			}
			if got := scalar(t, db, "SELECT count(*) FROM information_schema.tables WHERE table_schema='"+target+"'"); got != targetTables {
				t.Errorf("migration created shadow tables: target has %d tables, want %d", got, targetTables)
			}
			execSQL(t, db, "SET search_path TO "+original)
			if !reflect.DeepEqual(before, snapshot(t, db)) {
				t.Error("search_path rejection changed the original rows or sequences")
			}
			if state == "versioned" {
				if got := scalar(t, db, "SELECT count(*) FROM schema_migrations"); got != 4 {
					t.Errorf("changed original migration history: got %d versions", got)
				}
			} else {
				assertNoHistory(t, db)
				assertNoVersionColumns(t, db)
			}
		})
	}
}

func TestRejectFallbackHistoryBeforeCreatingLocalLedger(t *testing.T) {
	db := legacyDB(t)
	target := currentSchema(t, db)
	fallback := additionalSchema(t, db)
	// All application tables are local, but the visible history belongs elsewhere.
	execSQL(t, db, "CREATE TABLE "+fallback+".schema_migrations(version BIGINT PRIMARY KEY, name TEXT, checksum TEXT)")
	execSQL(t, db, "INSERT INTO "+fallback+".schema_migrations VALUES (77,'unrelated','unchanged')")
	before := snapshot(t, db)
	execSQL(t, db, "SET search_path TO "+target+","+fallback)
	err := Up(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "search_path") {
		t.Errorf("expected a clear fallback-history rejection, got %v", err)
	}
	execSQL(t, db, "SET search_path TO "+target)
	assertNoHistory(t, db)
	assertNoVersionColumns(t, db)
	if got := scalar(t, db, "SELECT version FROM "+fallback+".schema_migrations"); got != 77 {
		t.Errorf("modified another schema's ledger: version=%d", got)
	}
	if !reflect.DeepEqual(before, snapshot(t, db)) {
		t.Fatal("fallback-history rejection changed existing data")
	}
}

func TestRejectTemporaryFruitbarShadows(t *testing.T) {
	for _, relation := range []string{"products", "schema_migrations", "order_creations"} {
		t.Run(relation, func(t *testing.T) {
			db := legacyDB(t)
			before := snapshot(t, db)
			if relation != "schema_migrations" {
				execSQL(t, db, "CREATE TEMP TABLE "+relation+"(id BIGINT)")
			} else {
				execSQL(t, db, `CREATE TEMP TABLE schema_migrations(
					version BIGINT PRIMARY KEY, name TEXT, checksum TEXT, applied_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP)`)
			}
			err := Up(context.Background(), db)
			if err == nil || !strings.Contains(err.Error(), "search_path") {
				t.Errorf("expected a clear temporary-shadow rejection, got %v", err)
			}
			execSQL(t, db, "DROP TABLE pg_temp."+relation)
			assertNoHistory(t, db)
			assertNoVersionColumns(t, db)
			if !reflect.DeepEqual(before, snapshot(t, db)) {
				t.Fatal("temporary-shadow rejection changed original data")
			}
		})
	}
}

func TestMigrateWithUnrelatedFallbackSchema(t *testing.T) {
	db, target := migrationDB(t)
	fallback := additionalSchema(t, db)
	execSQL(t, db, "CREATE TABLE "+fallback+".unrelated(value TEXT)")
	execSQL(t, db, "INSERT INTO "+fallback+".unrelated VALUES ('keep')")
	execSQL(t, db, "SET search_path TO "+target+","+fallback)
	runMigrations(t, db)
	if got := scalar(t, db, "SELECT count(*) FROM users"); got != 3 {
		t.Fatalf("fresh schema has %d users, want 3", got)
	}
	if got := scalar(t, db, "SELECT count(*) FROM "+fallback+".unrelated WHERE value='keep'"); got != 1 {
		t.Fatal("migration changed unrelated fallback data")
	}
	if got := currentSchema(t, db); got != target {
		t.Fatalf("migration changed the session schema: %s", got)
	}
}

func TestRejectHiddenTemporaryFruitbarRelations(t *testing.T) {
	for _, relation := range []string{"products", "schema_migrations"} {
		t.Run(relation, func(t *testing.T) {
			db := legacyDB(t)
			target := currentSchema(t, db)
			before := snapshot(t, db)
			if relation == "products" {
				execSQL(t, db, "CREATE TEMP TABLE products(id BIGINT)")
			} else {
				definition := `schema_migrations(version BIGINT PRIMARY KEY, name TEXT NOT NULL,
					checksum TEXT NOT NULL, applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP)`
				execSQL(t, db, "CREATE TABLE "+definition)
				execSQL(t, db, "CREATE TEMP TABLE "+definition)
			}
			execSQL(t, db, "SET search_path TO "+target+",pg_temp")
			var resolved string
			if err := db.QueryRow(`SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
				WHERE c.oid=to_regclass($1)`, relation).Scan(&resolved); err != nil || resolved != target {
				t.Fatalf("test did not hide its temporary relation: schema=%q err=%v", resolved, err)
			}
			err := Up(context.Background(), db)
			if err == nil || !strings.Contains(err.Error(), "search_path") {
				t.Errorf("expected rejection before pinning could expose a hidden temp relation, got %v", err)
			}
			execSQL(t, db, "DROP TABLE pg_temp."+relation)
			assertNoVersionColumns(t, db)
			if relation == "schema_migrations" {
				if got := scalar(t, db, "SELECT count(*) FROM schema_migrations"); got != 0 {
					t.Errorf("migration wrote %d entries to the existing ledger", got)
				}
			} else {
				assertNoHistory(t, db)
			}
			if !reflect.DeepEqual(before, snapshot(t, db)) {
				t.Fatal("hidden temporary-shadow rejection changed original data")
			}
		})
	}
}
