package migrate

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tragicpixel/fruitbar/database"
	"github.com/tragicpixel/fruitbar/pkg/driver"
	pgdriver "github.com/tragicpixel/fruitbar/pkg/driver/postgres"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func assertInitialAuthVersions(t *testing.T, db *sql.DB) {
	t.Helper()
	if count := scalar(t, db, "SELECT count(*) FROM users WHERE auth_version IS NULL OR auth_version <> 1"); count != 0 {
		t.Fatalf("users contains %d accounts without initial auth version 1", count)
	}
}

// Include every pre-existing column, each ID sequence, existing migration
// history, and both live creation keys and tombstones in the upgrade comparison.
func authUpgradeSnapshot(t *testing.T, db *sql.DB, addedColumns ...string) map[string]string {
	t.Helper()
	result := snapshot(t, db, addedColumns...)
	for name, query := range map[string]string{
		"order_creations": `SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY actor_id, key), '[]'::jsonb)::text FROM order_creations t`,
		"prior_history":   `SELECT jsonb_agg(to_jsonb(t) ORDER BY version)::text FROM schema_migrations t WHERE version <= 3`,
	} {
		var data string
		if err := db.QueryRow(query).Scan(&data); err != nil {
			t.Fatal(err)
		}
		result[name] = data
	}
	return result
}

func TestAuthVersionMigrationUpgradesAndPreservesData(t *testing.T) {
	db, _ := migrationDB(t)
	files := fstest.MapFS{}
	for _, name := range []string{"0001_initial.sql", "0002_record_versions.sql", "0003_order_idempotency.sql"} {
		path := "migrations/" + name
		body, err := database.Migrations.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[path] = &fstest.MapFile{Data: body}
	}
	if err := up(context.Background(), db, files); err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, "UPDATE users SET name='Edited admin', password='keep-existing-hash', version=7 WHERE id=1")
	execSQL(t, db, "INSERT INTO users(name,password,role,version) VALUES ('Existing account','keep-another-hash','employee',9)")
	execSQL(t, db, "UPDATE products SET price=2.25, num_in_stock=0, version=4 WHERE id=1")
	execSQL(t, db, "UPDATE orders SET version=5 WHERE id=1")
	execSQL(t, db, "INSERT INTO order_creations(actor_id,key,request_hash,order_id) VALUES (1,'live-key',$1,1),(2,'deleted-key',$1,NULL)", strings.Repeat("a", 64))
	orm, err := gorm.Open(postgres.New(postgres.Config{Conn: db}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := pgdriver.SetupTables(&driver.DB{Postgres: orm}, &models.User{}, false); err == nil || !strings.Contains(err.Error(), "auth_version") {
		t.Fatalf("runtime schema check accepted a missing auth version: %v", err)
	}
	before := authUpgradeSnapshot(t, db, "auth_version")
	runMigrations(t, db)
	if !reflect.DeepEqual(before, authUpgradeSnapshot(t, db, "auth_version")) {
		t.Fatal("auth version upgrade changed existing data, sequences, history, or creation keys")
	}
	assertInitialAuthVersions(t, db)
	if err := pgdriver.SetupTables(&driver.DB{Postgres: orm}, &models.User{}, false); err != nil {
		t.Fatalf("runtime schema check rejected migrated accounts: %v", err)
	}
	if got := scalar(t, db, "INSERT INTO users(name,password,role) VALUES ('New account','new-hash','customer') RETURNING auth_version"); got != 1 {
		t.Fatalf("new account auth version=%d, want 1", got)
	}
	for _, value := range []any{nil, int64(0), int64(-1), models.MaxVersion + 1} {
		if _, err := db.Exec("UPDATE users SET auth_version=$1 WHERE id=1", value); err == nil {
			t.Fatalf("auth version constraint accepted %v", value)
		}
	}
	execSQL(t, db, "UPDATE users SET auth_version=$1 WHERE id=1", models.MaxVersion)
	before = authUpgradeSnapshot(t, db)
	runMigrations(t, db)
	if !reflect.DeepEqual(before, authUpgradeSnapshot(t, db)) {
		t.Fatal("repeated migration reset auth versions or changed saved data")
	}
	if got := scalar(t, db, "SELECT count(*) FROM schema_migrations"); got != 4 {
		t.Fatalf("recorded %d migrations, want 4", got)
	}
}
