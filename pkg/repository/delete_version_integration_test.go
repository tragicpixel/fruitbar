package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	orderrepo "github.com/tragicpixel/fruitbar/pkg/repository/order"
	productrepo "github.com/tragicpixel/fruitbar/pkg/repository/product"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
	"gorm.io/gorm"
)

func TestDeleteVersionBoundariesAndMissingRecords(t *testing.T) {
	db := testdb.Open(t)
	users := userrepo.NewPostgresUserRepo(db)
	products := productrepo.NewPostgresProductRepo(db)
	orders := orderrepo.NewPostgresOrderRepo(db)
	owner := models.User{Name: "owner", Password: "unused hash", Role: "customer"}
	product := models.Product{Name: "Boundary apple", Price: 1}
	for _, row := range []any{&owner, &product} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	order := models.Order{OwnerID: owner.ID, Items: []*models.Item{{ProductID: product.ID, Quantity: 1}}}
	if _, _, err := orders.Create(context.Background(), &order); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		model  any
		id     uint
		remove func(context.Context, uint, int64) error
	}{
		{"order", &models.Order{}, order.ID, func(ctx context.Context, id uint, version int64) error {
			return orders.Delete(ctx, id, version, owner.ID)
		}},
		{"product", &models.Product{}, product.ID, products.Delete},
		{"user", &models.User{}, owner.ID, users.Delete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, version := range []int64{0, -1, models.MaxVersion + 1} {
				if err := tc.remove(context.Background(), tc.id, version); err == nil {
					t.Fatalf("accepted invalid version %d", version)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := tc.remove(ctx, tc.id, 1); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled delete: %v", err)
			}
			if err := db.Model(tc.model).Where("id = ?", tc.id).Update("version", models.MaxVersion).Error; err != nil {
				t.Fatal(err)
			}
			if err := tc.remove(context.Background(), tc.id, 1); !errors.Is(err, repository.ErrConflict) {
				t.Fatalf("outdated delete: %v", err)
			}
			// A matching exhausted counter may still be deleted: deletion does not increment it.
			if err := tc.remove(context.Background(), tc.id, models.MaxVersion); err != nil {
				t.Fatalf("matching maximum version: %v", err)
			}
			if err := tc.remove(context.Background(), tc.id, models.MaxVersion); !errors.Is(err, gorm.ErrRecordNotFound) {
				t.Fatalf("missing record: %v", err)
			}
		})
	}
}

func TestDeleteChecksVersionAfterWaitingForConcurrentUpdate(t *testing.T) {
	for _, resource := range []string{"products", "users", "orders"} {
		t.Run(resource, func(t *testing.T) {
			db := testdb.Open(t)
			other := testdb.Connect(t, db)
			owner := models.User{Name: "concurrent-owner", Password: "unused hash", Role: "customer"}
			product := models.Product{Name: "Concurrent apple", Price: 1}
			for _, row := range []any{&owner, &product} {
				if err := db.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			order := models.Order{OwnerID: owner.ID, Items: []*models.Item{{ProductID: product.ID, Quantity: 1}}}
			if _, _, err := orderrepo.NewPostgresOrderRepo(db).Create(context.Background(), &order); err != nil {
				t.Fatal(err)
			}
			pid := cancellationBackendPID(t, db)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			// An outer transaction lets the real repository update finish while
			// holding its row lock until the competing deletion is waiting.
			tx := other.WithContext(ctx).Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			defer tx.Rollback()
			var remove func() error
			var verify func() bool
			switch resource {
			case "products":
				product.Price = 2
				if _, err := productrepo.NewPostgresProductRepo(tx).Update(ctx, &product, []string{"price"}); err != nil {
					t.Fatal(err)
				}
				repo := productrepo.NewPostgresProductRepo(db)
				remove = func() error { return repo.Delete(ctx, product.ID, 1) }
				verify = func() bool {
					saved, err := repo.GetByID(ctx, product.ID)
					return err == nil && saved.Version == 2 && saved.Price == 2
				}
			case "users":
				owner.Name = "updated-owner"
				if _, err := userrepo.NewPostgresUserRepo(tx).Update(ctx, &owner, []string{"name"}); err != nil {
					t.Fatal(err)
				}
				repo := userrepo.NewPostgresUserRepo(db)
				remove = func() error { return repo.Delete(ctx, owner.ID, 1) }
				verify = func() bool {
					saved, err := repo.GetByID(ctx, owner.ID)
					return err == nil && saved.Version == 2 && saved.Name == "updated-owner"
				}
			case "orders":
				order.Items[0].Quantity = 2
				if _, err := orderrepo.NewPostgresOrderRepo(tx).Update(ctx, &order, []string{"items"}); err != nil {
					t.Fatal(err)
				}
				repo := orderrepo.NewPostgresOrderRepo(db)
				remove = func() error { return repo.Delete(ctx, order.ID, 1, owner.ID) }
				verify = func() bool {
					saved, err := repo.GetByID(ctx, order.ID)
					return err == nil && saved.Version == 2 && len(saved.Items) == 1 && saved.Items[0].Quantity == 2
				}
			}
			results := make(chan error, 1)
			go func() { results <- remove() }()
			waitForDatabaseLock(t, tx, pid, "transactionid")
			if err := tx.Commit().Error; err != nil {
				t.Fatal(err)
			}
			if err := awaitDatabaseResult(t, results); !errors.Is(err, repository.ErrConflict) {
				t.Fatalf("delete accepted a concurrently changed version: %v", err)
			}
			if !verify() {
				t.Fatal("delete removed or changed the winning revision")
			}
		})
	}
}
