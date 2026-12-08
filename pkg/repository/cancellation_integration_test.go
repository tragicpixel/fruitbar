package repository_test

import (
	"context"
	"errors"
	"fmt"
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

func cancellationBackendPID(t *testing.T, db *gorm.DB) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var pid int
	if err := db.WithContext(ctx).Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	return pid
}

func waitForDatabaseLock(t *testing.T, observer *gorm.DB, pid int, kind string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var blocked bool
		if err := observer.WithContext(ctx).Raw("SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_locks WHERE pid = ? AND locktype = ? AND NOT granted)", pid, kind).Scan(&blocked).Error; err != nil {
			t.Fatal(err)
		}
		if blocked {
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal("database operation never reached the expected lock wait")
		}
	}
}

func awaitDatabaseResult(t *testing.T, results <-chan error) error {
	t.Helper()
	select {
	case err := <-results:
		return err
	case <-time.After(repository.DatabaseTimeout + 2*time.Second):
		t.Fatal("database operation did not return within its cancellation budget")
		return nil
	}
}

func TestBlockedRepositoryReadsRespectCancellation(t *testing.T) {
	for _, mode := range []string{"caller cancellation", "caller deadline", "repository deadline", "account lookup cancellation"} {
		t.Run(mode, func(t *testing.T) {
			db := testdb.Open(t)
			control := testdb.Connect(t, db)
			products := productrepo.NewPostgresProductRepo(db)
			product := &models.Product{Name: "Blocked read", Price: 1.25}
			if _, err := products.Create(context.Background(), product); err != nil {
				t.Fatal(err)
			}
			table := "products"
			read := func(ctx context.Context) error { _, err := products.GetByID(ctx, product.ID); return err }
			if mode == "account lookup cancellation" {
				table = "users"
				users := userrepo.NewPostgresUserRepo(db)
				if _, err := users.Create(context.Background(), &models.User{Name: "Lookup owner", Password: "unused hash", Role: "customer"}); err != nil {
					t.Fatal(err)
				}
				read = func(ctx context.Context) error {
					_, _, err := users.LookupAccounts(ctx, &repository.PageSeekOptions{RecordLimit: 10, Sort: "name", Order: "asc"}, nil)
					return err
				}
			}
			pid := cancellationBackendPID(t, db)
			controlContext, stopControl := context.WithTimeout(context.Background(), 10*time.Second)
			defer stopControl()
			blocker := control.WithContext(controlContext).Begin()
			if blocker.Error != nil {
				t.Fatal(blocker.Error)
			}
			defer blocker.Rollback()
			if err := blocker.Exec("LOCK TABLE " + table + " IN ACCESS EXCLUSIVE MODE").Error; err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithCancel(context.Background())
			if mode == "caller deadline" {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			}
			defer cancel()
			started := time.Now()
			results := make(chan error, 1)
			go func() { results <- read(ctx) }()
			waitForDatabaseLock(t, blocker, pid, "relation")
			want := context.DeadlineExceeded
			if mode == "caller cancellation" || mode == "account lookup cancellation" {
				cancel()
				want = context.Canceled
			}
			if err := awaitDatabaseResult(t, results); !errors.Is(err, want) {
				t.Fatalf("blocked read returned %v; want %v", err, want)
			}
			if mode == "repository deadline" {
				if ctx.Err() != nil {
					t.Fatal("repository deadline canceled its caller")
				}
				if elapsed := time.Since(started); elapsed < repository.DatabaseTimeout-100*time.Millisecond {
					t.Fatal("repository operation returned before its configured timeout")
				}
			}
			if err := blocker.Rollback().Error; err != nil {
				t.Fatal(err)
			}

			// Force a fresh driver connection even if this driver retained the old one.
			// It must retain the test schema, as real canceled queries can reconnect too.
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			pool.SetMaxIdleConns(0)
			pool.SetMaxIdleConns(1)
			stored, err := products.GetByID(context.Background(), product.ID)
			if err != nil || stored.Name != product.Name {
				t.Fatalf("pool did not recover in its isolated schema: %v", err)
			}
		})
	}
}

func TestCanceledOrderTransactionRestoresRowsAndReleasesLocks(t *testing.T) {
	db := testdb.Open(t)
	control := testdb.Connect(t, db)
	orders := orderrepo.NewPostgresOrderRepo(db)
	owner := models.User{Name: "cancellation-owner", Password: "unused hash", Role: "customer"}
	product := models.Product{Name: "Cancellation apple", Price: 1.25}
	for _, record := range []any{&owner, &product} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	order := &models.Order{OwnerID: owner.ID, TaxRate: .05, PaymentInfo: models.PaymentInfo{Cash: true}, Items: []*models.Item{{ProductID: product.ID, Quantity: 2}}}
	if _, _, err := orders.Create(context.Background(), order); err != nil {
		t.Fatal(err)
	}
	original, err := orders.GetByID(context.Background(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	gate := time.Now().UnixNano()
	// The trigger reaches the gate only after the parent version was updated and
	// its original lines deleted. This exercises rollback after real writes.
	trigger := fmt.Sprintf(`CREATE FUNCTION wait_for_item_insert() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF (SELECT version FROM orders WHERE id = NEW.order_id) <> %d THEN
				RAISE EXCEPTION 'parent update has not occurred';
			END IF;
			IF EXISTS (SELECT 1 FROM items WHERE order_id = NEW.order_id) THEN
				RAISE EXCEPTION 'original items have not been deleted';
			END IF;
			PERFORM pg_advisory_xact_lock(%d);
			RETURN NEW;
		END $$`, original.Version+1, gate)
	if err := db.Exec(trigger).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TRIGGER blocked_item_insert BEFORE INSERT ON items FOR EACH ROW EXECUTE FUNCTION wait_for_item_insert()").Error; err != nil {
		t.Fatal(err)
	}
	pid := cancellationBackendPID(t, db)
	controlContext, stopControl := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopControl()
	blocker := control.WithContext(controlContext).Begin()
	if blocker.Error != nil {
		t.Fatal(blocker.Error)
	}
	defer blocker.Rollback()
	if err := blocker.Exec("SELECT pg_advisory_xact_lock(?)", gate).Error; err != nil {
		t.Fatal(err)
	}
	candidate := &models.Order{Model: gorm.Model{ID: original.ID}, Version: original.Version, OwnerID: owner.ID, TaxRate: .05, PaymentInfo: models.PaymentInfo{Cash: false}, Items: []*models.Item{{ProductID: product.ID, Quantity: 9}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	results := make(chan error, 1)
	go func() { _, err := orders.Update(ctx, candidate, nil, owner.ID); results <- err }()
	waitForDatabaseLock(t, blocker, pid, "advisory")
	cancel()
	if err := awaitDatabaseResult(t, results); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled transaction returned %v", err)
	}
	// Reacquiring the parent row while still holding the gate proves the canceled
	// writer released its locks, rather than merely returning while SQL kept running.
	probe, stopProbe := context.WithTimeout(context.Background(), 2*time.Second)
	defer stopProbe()
	var lockedID uint
	if err := blocker.WithContext(probe).Raw("SELECT id FROM orders WHERE id = ? FOR UPDATE", original.ID).Scan(&lockedID).Error; err != nil || lockedID != original.ID {
		t.Fatalf("canceled transaction retained its order lock: %v", err)
	}
	if err := blocker.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	stored, err := orders.GetByID(context.Background(), original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != original.Version || stored.Total != original.Total || stored.Tax != original.Tax || stored.Subtotal != original.Subtotal || stored.PaymentInfo != original.PaymentInfo || !stored.UpdatedAt.Equal(original.UpdatedAt) {
		t.Fatal("canceled transaction changed the saved order")
	}
	if len(stored.Items) != 1 || stored.Items[0].ID != original.Items[0].ID || stored.Items[0].Quantity != original.Items[0].Quantity || stored.Items[0].UnitPrice != original.Items[0].UnitPrice {
		t.Fatal("canceled transaction replaced or lost its original items")
	}
	updated, err := orders.Update(context.Background(), candidate, nil, owner.ID)
	if err != nil || updated.Version != original.Version+1 || len(updated.Items) != 1 || updated.Items[0].Quantity != 9 {
		t.Fatalf("pool or transaction did not recover after cancellation: %v", err)
	}
}
