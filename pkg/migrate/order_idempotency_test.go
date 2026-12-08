package migrate

import (
	"context"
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
)

func TestOrderIdempotencyMigrationUpgradesAndPreservesLedger(t *testing.T) {
	db, _ := migrationDB(t)
	files := fstest.MapFS{}
	for _, name := range []string{"0001_initial.sql", "0002_record_versions.sql"} {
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
	before := snapshot(t, db, "auth_version")
	runMigrations(t, db)
	if !reflect.DeepEqual(before, snapshot(t, db, "auth_version")) {
		t.Fatal("adding the creation ledger changed existing records or sequences")
	}
	orm, err := gorm.Open(postgres.New(postgres.Config{Conn: db}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := pgdriver.SetupTables(&driver.DB{Postgres: orm}, &models.OrderCreation{}, false); err != nil {
		t.Fatalf("runtime schema check rejected the migrated ledger: %v", err)
	}
	const key = "saved-create-key"
	hash := strings.Repeat("a", 64)
	if _, err := db.Exec("INSERT INTO order_creations(actor_id,key,request_hash,order_id) VALUES(1,$1,$2,1)", key, hash); err != nil {
		t.Fatal(err)
	}
	for name, statement := range map[string]string{
		"duplicate actor key": "INSERT INTO order_creations(actor_id,key,request_hash,order_id) SELECT actor_id,key,request_hash,order_id FROM order_creations",
		"invalid key":         "UPDATE order_creations SET key='invalid key'",
		"invalid hash":        "UPDATE order_creations SET request_hash='not-a-sha256-hash'",
		"missing actor":       "UPDATE order_creations SET actor_id=999999",
		"missing order":       "UPDATE order_creations SET order_id=999999",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := db.Exec(statement); err == nil {
				t.Fatal("ledger accepted an invalid record")
			}
		})
	}
	runMigrations(t, db)
	if got := scalar(t, db, "SELECT count(*) FROM order_creations WHERE actor_id=1 AND key='saved-create-key' AND order_id=1"); got != 1 {
		t.Fatal("repeated migration changed the saved idempotency record")
	}
	// The tombstone is permanent for this actor and key; deleting the order must
	// never allow a later retry to create a replacement order.
	execSQL(t, db, "DELETE FROM items WHERE order_id=1; DELETE FROM orders WHERE id=1")
	if got := scalar(t, db, "SELECT count(*) FROM order_creations WHERE actor_id=1 AND key='saved-create-key' AND order_id IS NULL"); got != 1 {
		t.Fatal("deleting an order removed its idempotency tombstone")
	}
	execSQL(t, db, "DELETE FROM users WHERE id=1")
	if got := scalar(t, db, "SELECT count(*) FROM order_creations"); got != 0 {
		t.Fatal("deleting an actor left its creation ledger behind")
	}
}
