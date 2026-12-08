package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tragicpixel/fruitbar/database"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMigrationFiles(t *testing.T) {
	migrations, err := loadMigrations(database.Migrations)
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 4 || migrations[0].name != "initial" || migrations[1].name != "record_versions" || migrations[2].name != "order_idempotency" || migrations[3].name != "auth_versions" {
		t.Fatalf("unexpected migration sequence: %+v", migrations)
	}
	unix := fstest.MapFS{"migrations/0001_example.sql": {Data: []byte("SELECT 1;\nSELECT 2;\n")}}
	windows := fstest.MapFS{"migrations/0001_example.sql": {Data: []byte("SELECT 1;\r\nSELECT 2;\r\n")}}
	left, _ := loadMigrations(unix)
	right, _ := loadMigrations(windows)
	if left[0].checksum != right[0].checksum {
		t.Fatal("migration checksums depend on checkout line endings")
	}
	for _, files := range []fstest.MapFS{
		{},
		{"migrations/0002_gap.sql": {Data: []byte("SELECT 1")}},
		{"migrations/0001_empty.sql": {Data: []byte(" \n")}},
		{"migrations/initial.sql": {Data: []byte("SELECT 1")}},
		{"migrations/0001_a.sql": {Data: []byte("SELECT 1")}, "migrations/0001_b.sql": {Data: []byte("SELECT 1")}},
	} {
		if _, err := loadMigrations(files); err == nil {
			t.Fatalf("accepted invalid migration files: %v", files)
		}
	}
}

// Migration tests use their own empty schemas rather than AutoMigrate, so the
// checked-in SQL, adoption path, and demo seeds are the code under test.
func migrationDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	pool := openPool(t)
	schema := fmt.Sprintf("fruitbar_migrate_%d", time.Now().UnixNano())
	execSQL(t, pool, "CREATE SCHEMA "+schema)
	t.Cleanup(func() {
		if _, err := pool.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	execSQL(t, pool, "SET search_path TO "+schema)
	return pool, schema
}

func openPool(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("FRUITBAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FRUITBAR_TEST_DATABASE_URL to run PostgreSQL migration integration tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	t.Cleanup(func() { pool.Close() })
	return pool
}

func execSQL(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func runMigrations(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := Up(ctx, db); err != nil {
		t.Fatal(err)
	}
}

func scalar(t *testing.T, db *sql.DB, query string) int64 {
	t.Helper()
	var value int64
	if err := db.QueryRow(query).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestMigrateFreshAndRepeat(t *testing.T) {
	db, _ := migrationDB(t)
	runMigrations(t, db)
	for table, want := range map[string]int64{"users": 3, "products": 4, "orders": 1, "items": 2, "order_creations": 0, "schema_migrations": 4} {
		if got := scalar(t, db, "SELECT count(*) FROM "+table); got != want {
			t.Fatalf("%s count=%d, want %d", table, got, want)
		}
	}
	for name, password := range map[string]string{"admin": "DemoAdmin1!", "employee": "DemoEmployee1!", "customer": "DemoCustomer1!"} {
		var hash string
		if err := db.QueryRow("SELECT password FROM users WHERE name=$1", name).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
			t.Fatalf("documented demo login does not match the seed for %s", name)
		}
	}
	assertVersions(t, db)
	assertInitialAuthVersions(t, db)
	before := snapshot(t, db)
	runMigrations(t, db)
	if !reflect.DeepEqual(before, snapshot(t, db)) {
		t.Fatal("repeated migration changed data or sequences")
	}
	for _, value := range []int64{0, 9007199254740992} {
		if _, err := db.Exec("UPDATE products SET version=$1 WHERE id=1", value); err == nil {
			t.Fatalf("version constraint accepted %d", value)
		}
	}
	if got := scalar(t, db, "INSERT INTO products(name, price, num_in_stock) VALUES ('New product', 1.25, 0) RETURNING version"); got != 1 {
		t.Fatalf("new product version=%d, want 1", got)
	}
}

func legacyDB(t *testing.T) *sql.DB {
	t.Helper()
	db, _ := migrationDB(t)
	initial, err := database.Migrations.ReadFile("migrations/0001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, string(initial))
	return db
}

func snapshot(t *testing.T, db *sql.DB, addedColumns ...string) map[string]string {
	t.Helper()
	result := make(map[string]string)
	projection := "to_jsonb(t)"
	// Upgrade comparisons omit only columns introduced by the migrations under
	// test. Ordinary snapshots retain every column, including both revisions.
	for _, column := range addedColumns {
		projection += " - '" + strings.ReplaceAll(column, "'", "''") + "'"
	}
	for _, table := range []string{"users", "products", "orders", "items"} {
		var data string
		if err := db.QueryRow("SELECT COALESCE(jsonb_agg(" + projection + " ORDER BY id), '[]'::jsonb)::text FROM " + table + " t").Scan(&data); err != nil {
			t.Fatal(err)
		}
		result[table] = data
		if err := db.QueryRow("SELECT last_value::text || ':' || is_called::text FROM " + table + "_id_seq").Scan(&data); err != nil {
			t.Fatal(err)
		}
		result[table+"_sequence"] = data
	}
	return result
}

func assertVersions(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, table := range []string{"users", "products", "orders"} {
		if count := scalar(t, db, "SELECT count(*) FROM "+table+" WHERE version IS NULL OR version <> 1"); count != 0 {
			t.Fatalf("%s contains %d records without initial version 1", table, count)
		}
	}
}

func TestAdoptLegacyPreservesExistingRecordsAndSequences(t *testing.T) {
	db := legacyDB(t)
	// Include edited seed records, zero values, custom credentials, additional rows,
	// and changed ID sequences. None may be reset by adoption or the upgrade.
	execSQL(t, db, "UPDATE users SET name='Renamed admin', password='preserved-existing-hash' WHERE name='admin'")
	execSQL(t, db, "UPDATE products SET name='Edited Apple', symbol='', price=2.25, num_in_stock=0 WHERE name='Apple'")
	execSQL(t, db, "INSERT INTO users(name,password,role) VALUES ('Existing customer','existing-hash','customer')")
	execSQL(t, db, "INSERT INTO products(name,symbol,price,num_in_stock) VALUES ('Existing product','',7.25,9)")
	execSQL(t, db, `INSERT INTO orders(owner_id,cash,tax_rate,subtotal,tax,total)
		SELECT id,false,0.05,14.50,0.73,15.23 FROM users WHERE name='Existing customer'`)
	execSQL(t, db, `INSERT INTO items(order_id,product_id,quantity,unit_price)
		SELECT o.id,p.id,2,7.25 FROM orders o JOIN users u ON u.id=o.owner_id
		CROSS JOIN products p WHERE u.name='Existing customer' AND p.name='Existing product'`)
	before := snapshot(t, db, "version", "auth_version")
	runMigrations(t, db)
	assertVersions(t, db)
	assertInitialAuthVersions(t, db)
	if !reflect.DeepEqual(before, snapshot(t, db, "version", "auth_version")) {
		t.Fatal("legacy adoption changed existing records or ID sequences")
	}
	if got := scalar(t, db, "SELECT count(*) FROM users WHERE name='admin'"); got != 0 {
		t.Fatal("adoption recreated a renamed demo account")
	}
	if got := scalar(t, db, "SELECT count(*) FROM schema_migrations"); got != 4 {
		t.Fatalf("recorded %d migrations, want 4", got)
	}
	before = snapshot(t, db)
	runMigrations(t, db)
	if !reflect.DeepEqual(before, snapshot(t, db)) {
		t.Fatal("repeated adoption changed records or ID sequences")
	}
}

func assertNoHistory(t *testing.T, db *sql.DB) {
	t.Helper()
	var absent bool
	if err := db.QueryRow("SELECT to_regclass('schema_migrations') IS NULL").Scan(&absent); err != nil {
		t.Fatal(err)
	}
	if !absent {
		t.Fatal("failed migration left a history table behind")
	}
}

func TestRejectUnsupportedLegacySchemas(t *testing.T) {
	t.Run("partial tables", func(t *testing.T) {
		db, _ := migrationDB(t)
		execSQL(t, db, "CREATE TABLE users(id BIGINT PRIMARY KEY)")
		if err := Up(context.Background(), db); err == nil {
			t.Fatal("adopted a partial schema")
		}
		assertNoHistory(t, db)
	})
	for name, change := range map[string]string{
		"missing legacy price snapshot": "ALTER TABLE items DROP COLUMN unit_price",
		"wrong numeric precision":       "ALTER TABLE products ALTER COLUMN price TYPE NUMERIC(16,2)",
		"nullable owner":                "ALTER TABLE orders ALTER COLUMN owner_id DROP NOT NULL",
		"missing ownership reference":   "ALTER TABLE orders DROP CONSTRAINT orders_owner_id_fkey",
		"missing unique username":       "ALTER TABLE users DROP CONSTRAINT users_name_key",
		"missing ID sequence default":   "ALTER TABLE products ALTER COLUMN id DROP DEFAULT",
	} {
		t.Run(name, func(t *testing.T) {
			db := legacyDB(t)
			execSQL(t, db, change)
			before := snapshot(t, db)
			if err := Up(context.Background(), db); err == nil {
				t.Fatal("adopted an incompatible schema")
			}
			assertNoHistory(t, db)
			if !reflect.DeepEqual(before, snapshot(t, db)) {
				t.Fatal("rejecting a legacy schema changed its data")
			}
		})
	}
}

func TestFailedMigrationRollsBackDDLHistoryAndData(t *testing.T) {
	db := legacyDB(t)
	before := snapshot(t, db)
	initial, _ := database.Migrations.ReadFile("migrations/0001_initial.sql")
	files := fstest.MapFS{
		"migrations/0001_initial.sql": {Data: initial},
		"migrations/0002_failure.sql": {Data: []byte("ALTER TABLE products ADD COLUMN should_rollback TEXT; UPDATE products SET name='should rollback'; SELECT missing_migration_function();")},
	}
	if err := up(context.Background(), db, files); err == nil {
		t.Fatal("invalid migration unexpectedly succeeded")
	}
	assertNoHistory(t, db)
	if got := scalar(t, db, "SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND column_name='should_rollback'"); got != 0 {
		t.Fatal("failed migration left its added column behind")
	}
	if !reflect.DeepEqual(before, snapshot(t, db)) {
		t.Fatal("failed migration changed existing data")
	}
	runMigrations(t, db) // A corrected run can acquire the lock and complete.
}

func TestRejectChangedOrNewerMigrationHistory(t *testing.T) {
	for name, change := range map[string]string{
		"changed checksum": "UPDATE schema_migrations SET checksum='changed' WHERE version=1",
		"newer version":    "INSERT INTO schema_migrations(version,name,checksum) VALUES(5,'future','future')",
	} {
		t.Run(name, func(t *testing.T) {
			db, _ := migrationDB(t)
			runMigrations(t, db)
			before := snapshot(t, db)
			execSQL(t, db, change)
			if err := Up(context.Background(), db); err == nil {
				t.Fatal("accepted mismatched migration history")
			}
			if !reflect.DeepEqual(before, snapshot(t, db)) {
				t.Fatal("history rejection changed existing data")
			}
		})
	}
}

func TestConcurrentMigrationRuns(t *testing.T) {
	first, schema := migrationDB(t)
	second := openPool(t)
	execSQL(t, second, "SET search_path TO "+schema)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := make(chan struct{})
	errors := make(chan error, 2)
	for _, pool := range []*sql.DB{first, second} {
		go func(db *sql.DB) {
			<-start
			errors <- Up(ctx, db)
		}(pool)
	}
	close(start)
	for range 2 {
		if err := <-errors; err != nil {
			t.Error(err)
		}
	}
	if t.Failed() {
		return
	}
	if got := scalar(t, first, "SELECT count(*) FROM schema_migrations"); got != 4 {
		t.Fatalf("concurrent runs recorded %d migrations", got)
	}
	if got := scalar(t, first, "SELECT count(*) FROM users"); got != 3 {
		t.Fatalf("concurrent runs created %d seed users", got)
	}
}

func TestEmbeddedInitialMigrationHasNoTransactionCommands(t *testing.T) {
	// The migrator owns the transaction. An embedded COMMIT would defeat rollback
	// and release its advisory lock before the migration history is recorded.
	migrations, err := loadMigrations(database.Migrations)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		for _, line := range strings.Split(m.sql, "\n") {
			line = strings.ToUpper(strings.TrimSpace(line))
			if line == "BEGIN;" || line == "COMMIT;" || line == "ROLLBACK;" {
				t.Fatalf("migration %d contains its own transaction command", m.version)
			}
		}
	}
}
