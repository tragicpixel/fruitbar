package order

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/driver"
	pgdriver "github.com/tragicpixel/fruitbar/pkg/driver/postgres"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	"gorm.io/gorm"
)

func TestOrderListNamesUseOnePublicProjectionForEachPage(t *testing.T) {
	db := testdb.Open(t)
	owners := []models.User{
		{Name: "Avery account", Password: "private hash A", Role: "customer"},
		{Name: "Blair account", Password: "private hash B", Role: "employee"},
		{Name: "Casey account", Password: "private hash C", Role: "admin"},
	}
	if err := db.Create(&owners).Error; err != nil {
		t.Fatal(err)
	}
	orders := []models.Order{{OwnerID: owners[0].ID}, {OwnerID: owners[0].ID}, {OwnerID: owners[1].ID}, {OwnerID: owners[1].ID}, {OwnerID: owners[2].ID}}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasColumn(&models.Order{}, "owner_name") {
		t.Fatal("account name must not become an orders schema column")
	}
	if err := pgdriver.SetupTables(&driver.DB{Postgres: db}, &models.Order{}, false); err != nil {
		t.Fatalf("runtime schema check should not require an account-name migration: %v", err)
	}
	var queries int
	var projectedIDs []uint
	// Observe real executed queries and their result projection: page size and
	// repeated owners must not turn account enrichment into per-order lookups.
	if err := db.Callback().Query().After("gorm:query").Register("test:owner-projection", func(tx *gorm.DB) {
		if tx.Statement.Table != "users" {
			return
		}
		queries++
		if !reflect.DeepEqual(tx.Statement.Selects, []string{"id", "name"}) {
			t.Errorf("queried private account columns: %v", tx.Statement.Selects)
		}
		accounts, ok := tx.Statement.Dest.(*[]models.AccountOption)
		if !ok {
			t.Errorf("loaded account metadata instead of the public projection: %T", tx.Statement.Dest)
			return
		}
		for _, account := range *accounts {
			projectedIDs = append(projectedIDs, account.ID)
		}
	}); err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresOrderRepo(db)
	opts := &repository.PageSeekOptions{Sort: "id", Order: "asc", Offset: 1, RecordLimit: 3}
	page, err := repo.Fetch(context.Background(), opts)
	if err != nil || len(page) != 3 || page[0].ID != orders[1].ID || page[1].ID != orders[2].ID || page[2].ID != orders[3].ID {
		t.Fatalf("projection changed page membership: %+v, %v", page, err)
	}
	if page[0].OwnerName != owners[0].Name || page[1].OwnerName != owners[1].Name || page[2].OwnerName != owners[1].Name {
		t.Fatalf("mixed or repeated owners received incorrect names: %+v", page)
	}
	sort.Slice(projectedIDs, func(i, j int) bool { return projectedIDs[i] < projectedIDs[j] })
	if queries != 1 || !reflect.DeepEqual(projectedIDs, []uint{owners[0].ID, owners[1].ID}) {
		t.Fatalf("page performed %d account queries for owners %v", queries, projectedIDs)
	}
	if err := db.Model(&owners[1]).Update("name", "Renamed Blair").Error; err != nil {
		t.Fatal(err)
	}
	queries, projectedIDs = 0, nil
	page, err = repo.Fetch(context.Background(), opts)
	if err != nil || len(page) != 3 || page[1].OwnerName != "Renamed Blair" || page[2].OwnerName != "Renamed Blair" || queries != 1 {
		t.Fatalf("next read did not refresh the account name: %+v, %v", page, err)
	}
	queries, projectedIDs = 0, nil
	opts.OwnerID, opts.RecordLimit, opts.Order = &owners[1].ID, 1, "desc"
	page, err = repo.Fetch(context.Background(), opts)
	if err != nil || len(page) != 1 || page[0].ID != orders[2].ID || page[0].OwnerName != "Renamed Blair" || queries != 1 || !reflect.DeepEqual(projectedIDs, []uint{owners[1].ID}) {
		t.Fatalf("owner filter, offset, sort, or projection changed: %+v, %v", page, err)
	}
	count, err := repo.Count(context.Background(), opts)
	if err != nil || count != 2 {
		t.Fatalf("name enrichment changed filtered count: %d, %v", count, err)
	}
	queries = 0
	opts.Offset = 100
	page, err = repo.Fetch(context.Background(), opts)
	if err != nil || page == nil || len(page) != 0 || queries != 0 {
		t.Fatalf("empty page performed an account lookup: queries=%d page=%+v err=%v", queries, page, err)
	}
	single, err := repo.GetByID(context.Background(), orders[2].ID)
	if err != nil || single.OwnerName != "" {
		t.Fatalf("account name should be a list-only projection: %+v, %v", single, err)
	}
}

func TestOrderListDoesNotHideAccountLookupFailures(t *testing.T) {
	for _, failure := range []string{"missing owner", "query failure", "caller cancellation"} {
		t.Run(failure, func(t *testing.T) {
			db := testdb.Open(t)
			owner := models.User{Name: "Owner", Password: "private hash", Role: "customer"}
			if err := db.Create(&owner).Error; err != nil {
				t.Fatal(err)
			}
			order := models.Order{OwnerID: owner.ID}
			if failure == "missing owner" {
				order.OwnerID = 999999 // Model-only schema can represent legacy bad data.
			}
			if err := db.Create(&order).Error; err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if failure == "query failure" {
				if err := db.Exec("ALTER TABLE users DROP COLUMN name").Error; err != nil {
					t.Fatal(err)
				}
			}
			if failure == "caller cancellation" {
				// Cancellation arrives after the order query succeeds, just before
				// its account projection. Both queries must share the caller context.
				if err := db.Callback().Query().Before("gorm:query").Register("test:cancel-owner-query", func(tx *gorm.DB) {
					if tx.Statement.Table == "users" {
						cancel()
					}
				}); err != nil {
					t.Fatal(err)
				}
			}
			page, err := NewPostgresOrderRepo(db).Fetch(ctx, &repository.PageSeekOptions{Sort: "id", Order: "asc", RecordLimit: 10})
			if err == nil || page != nil {
				t.Fatalf("returned a successful list with missing account names: %+v, %v", page, err)
			}
			if failure == "caller cancellation" && !errors.Is(err, context.Canceled) {
				t.Fatalf("account query ignored caller cancellation: %v", err)
			}
		})
	}
}
