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
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	"gorm.io/gorm"
)

type creationFixture struct {
	db       *gorm.DB
	orders   repository.Order
	owner    models.User
	staff    models.User
	products [2]models.Product
}

func newCreationFixture(t *testing.T) creationFixture {
	t.Helper()
	f := creationFixture{db: testdb.Open(t),
		owner:    models.User{Name: "creation-owner", Password: "unused hash", Role: "customer"},
		staff:    models.User{Name: "creation-staff", Password: "unused hash", Role: "employee"},
		products: [2]models.Product{{Name: "Apple", Price: 1.25}, {Name: "Banana", Price: .75}},
	}
	for _, record := range []any{&f.owner, &f.staff, &f.products[0], &f.products[1]} {
		if err := f.db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	f.orders = orderrepo.NewPostgresOrderRepo(f.db)
	return f
}

func (f creationFixture) request() *models.Order {
	return &models.Order{OwnerID: f.owner.ID, TaxRate: .05, PaymentInfo: models.PaymentInfo{Cash: true},
		Items: []*models.Item{{ProductID: f.products[0].ID, Quantity: 2}, {ProductID: f.products[1].ID, Quantity: 1}}}
}

func assertCreationCounts(t *testing.T, db *gorm.DB, orders, items, ledger int64) {
	t.Helper()
	for _, check := range []struct {
		model any
		want  int64
	}{{&models.Order{}, orders}, {&models.Item{}, items}, {&models.OrderCreation{}, ledger}} {
		var got int64
		if err := db.Unscoped().Model(check.model).Count(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got != check.want {
			t.Fatalf("%T rows=%d, want %d", check.model, got, check.want)
		}
	}
}

func TestOrderCreationReplayNormalizesRequestAndReturnsCurrentRecord(t *testing.T) {
	f := newCreationFixture(t)
	const key = "normalized-retry"
	first, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.staff.ID, key, false)
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 || first.Total != 3.41 || len(first.Items) != 2 || first.Items[0].ID == 0 {
		t.Fatalf("incorrect created order: %+v", first)
	}
	// Normalization ignores line order and server-derived values. A restarted
	// repository instance also uses the persisted ledger, with no process cache.
	retry := f.request()
	retry.Items[0], retry.Items[1] = retry.Items[1], retry.Items[0]
	retry.TaxRate, retry.Subtotal, retry.Total = .2, 999, 999
	retry.Items[0].UnitPrice = 123
	restarted := orderrepo.NewPostgresOrderRepo(testdb.Connect(t, f.db))
	replayed, err := restarted.CreateIdempotent(context.Background(), retry, f.staff.ID, key, false)
	if err != nil || replayed.ID != first.ID || replayed.Total != first.Total || replayed.Version != first.Version {
		t.Fatalf("normalized retry changed the saved order: %+v, %v", replayed, err)
	}
	edit := f.request()
	edit.ID, edit.Version = first.ID, first.Version
	edit.Items = []*models.Item{{ProductID: f.products[0].ID, Quantity: 4}}
	edit.PaymentInfo.Cash = false
	updated, err := f.orders.Update(context.Background(), edit, []string{"items", "paymentinfo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&f.products[0]).Update("price", 9).Error; err != nil {
		t.Fatal(err)
	}
	replayed, err = restarted.CreateIdempotent(context.Background(), retry, f.staff.ID, key, false)
	if err != nil || replayed.ID != first.ID || replayed.Version != 2 || replayed.Total != updated.Total || replayed.PaymentInfo.Cash || len(replayed.Items) != 1 || replayed.Items[0].ID != updated.Items[0].ID || replayed.Items[0].UnitPrice != 1.25 {
		t.Fatalf("retry did not return the current saved revision: %+v, %v", replayed, err)
	}
	assertCreationCounts(t, f.db, 1, 1, 1)
}

func TestOrderCreationRejectsChangedRequestAndScopesKeyToActor(t *testing.T) {
	f := newCreationFixture(t)
	const key = "per-actor-key"
	first, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.staff.ID, key, false)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*models.Order){
		"owner":    func(o *models.Order) { o.OwnerID = f.staff.ID },
		"payment":  func(o *models.Order) { o.PaymentInfo.Cash = false },
		"quantity": func(o *models.Order) { o.Items[0].Quantity++ },
		"products": func(o *models.Order) { o.Items = o.Items[:1] },
	} {
		t.Run(name, func(t *testing.T) {
			changed := f.request()
			change(changed)
			if _, err := f.orders.CreateIdempotent(context.Background(), changed, f.staff.ID, key, false); !errors.Is(err, repository.ErrIdempotencyConflict) {
				t.Fatalf("changed payload returned %v, want idempotency conflict", err)
			}
		})
	}
	assertCreationCounts(t, f.db, 1, 2, 1)
	second, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.owner.ID, key, true)
	if err != nil || second.ID == first.ID {
		t.Fatalf("different actors shared a retry key: %+v, %v", second, err)
	}
	assertCreationCounts(t, f.db, 2, 4, 2)
}

func TestOrderCreationRollbackDoesNotReserveKey(t *testing.T) {
	f := newCreationFixture(t)
	const key = "failed-attempt"
	missing := f.request()
	missing.Items[0].ProductID = 999999
	if _, err := f.orders.CreateIdempotent(context.Background(), missing, f.staff.ID, key, false); !errors.Is(err, orderrepo.ErrInvalidOrder) {
		t.Fatalf("missing reference returned %v", err)
	}
	assertCreationCounts(t, f.db, 0, 0, 0)
	if err := f.db.Exec("ALTER TABLE items ADD CONSTRAINT test_quantity CHECK (quantity < 5)").Error; err != nil {
		t.Fatal(err)
	}
	bad := f.request()
	bad.Items[0].Quantity = 6
	if _, err := f.orders.CreateIdempotent(context.Background(), bad, f.staff.ID, key, false); err == nil {
		t.Fatal("child insert should have failed")
	}
	assertCreationCounts(t, f.db, 0, 0, 0)
	if _, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.staff.ID, key, false); err != nil {
		t.Fatalf("rolled-back request reserved its key: %v", err)
	}
	assertCreationCounts(t, f.db, 1, 2, 1)
}

func TestOrderCreationDeletionAndCurrentOwnership(t *testing.T) {
	f := newCreationFixture(t)
	const key = "customer-created-order"
	created, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.owner.ID, key, true)
	if err != nil {
		t.Fatal(err)
	}
	edit := f.request()
	edit.ID, edit.Version, edit.OwnerID = created.ID, created.Version, f.staff.ID
	updated, err := f.orders.Update(context.Background(), edit, []string{"ownerid"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.owner.ID, key, true); !errors.Is(err, orderrepo.ErrForbidden) {
		t.Fatalf("customer read a reassigned order through retry: %v", err)
	}
	if _, err := f.orders.CreateIdempotent(context.Background(), edit, f.owner.ID, "another-key", true); !errors.Is(err, orderrepo.ErrForbidden) {
		t.Fatalf("customer created another owner's order: %v", err)
	}
	assertCreationCounts(t, f.db, 1, 2, 1)
	if err := f.orders.Delete(context.Background(), created.ID, created.Version); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("stale deletion returned %v", err)
	}
	assertCreationCounts(t, f.db, 1, 2, 1)
	var live models.OrderCreation
	if err := f.db.Where("actor_id = ? AND key = ?", f.owner.ID, key).First(&live).Error; err != nil || live.OrderID == nil || *live.OrderID != created.ID {
		t.Fatalf("stale deletion damaged the idempotency ledger: %v", err)
	}
	if err := f.orders.Delete(context.Background(), created.ID, updated.Version); err != nil {
		t.Fatal(err)
	}
	var tombstone models.OrderCreation
	if err := f.db.Where("actor_id = ? AND key = ?", f.owner.ID, key).First(&tombstone).Error; err != nil || tombstone.OrderID != nil {
		t.Fatalf("order deletion did not retain a tombstone: %+v, %v", tombstone, err)
	}
	if _, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.owner.ID, key, true); !errors.Is(err, repository.ErrIdempotencyUnavailable) {
		t.Fatalf("deleted order was recreated by retry: %v", err)
	}
	assertCreationCounts(t, f.db, 0, 0, 1)
}

// gateOrderCreation blocks the first item insert, after the new ledger and
// parent order are both written. Each fixture owns its schema and trigger.
func gateOrderCreation(t *testing.T, db *gorm.DB) *gorm.DB {
	t.Helper()
	control := testdb.Connect(t, db)
	gate := time.Now().UnixNano()
	trigger := fmt.Sprintf(`CREATE FUNCTION wait_for_order_creation() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM orders WHERE id = NEW.order_id)
				OR NOT EXISTS (SELECT 1 FROM order_creations WHERE order_id IS NULL) THEN
				RAISE EXCEPTION 'ledger and parent have not both been written';
			END IF;
			PERFORM pg_advisory_xact_lock(%d);
			RETURN NEW;
		END $$`, gate)
	if err := db.Exec(trigger).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TRIGGER blocked_order_creation BEFORE INSERT ON items FOR EACH ROW EXECUTE FUNCTION wait_for_order_creation()").Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	blocker := control.WithContext(ctx).Begin()
	if blocker.Error != nil {
		t.Fatal(blocker.Error)
	}
	t.Cleanup(func() { blocker.Rollback() })
	if err := blocker.Exec("SELECT pg_advisory_xact_lock(?)", gate).Error; err != nil {
		t.Fatal(err)
	}
	return blocker
}

func TestConcurrentOrderCreationRetriesCommitOnlyOneOrder(t *testing.T) {
	f := newCreationFixture(t)
	secondDB := testdb.Connect(t, f.db)
	secondRepo := orderrepo.NewPostgresOrderRepo(secondDB)
	firstPID := cancellationBackendPID(t, f.db)
	secondPID := cancellationBackendPID(t, secondDB)
	blocker := gateOrderCreation(t, f.db)
	type result struct {
		order *models.Order
		err   error
	}
	results := make(chan result, 2)
	go func() {
		order, err := f.orders.CreateIdempotent(context.Background(), f.request(), f.staff.ID, "overlapping-retry", false)
		results <- result{order, err}
	}()
	waitForDatabaseLock(t, blocker, firstPID, "advisory")
	go func() {
		order, err := secondRepo.CreateIdempotent(context.Background(), f.request(), f.staff.ID, "overlapping-retry", false)
		results <- result{order, err}
	}()
	// The second insert must actually overlap and wait on the first transaction's
	// unique key; merely starting two goroutines does not prove concurrency.
	waitForDatabaseLock(t, blocker, secondPID, "transactionid")
	if err := blocker.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	var originalID uint
	for range 2 {
		select {
		case got := <-results:
			if got.err != nil {
				t.Fatal(got.err)
			}
			if originalID != 0 && originalID != got.order.ID {
				t.Fatalf("concurrent retries created different orders: %d and %d", originalID, got.order.ID)
			}
			originalID = got.order.ID
		case <-time.After(repository.DatabaseTimeout + time.Second):
			t.Fatal("concurrent creation did not complete")
		}
	}
	assertCreationCounts(t, f.db, 1, 2, 1)
}

func TestCanceledOrderCreationRollsBackKeyAndRecoversPool(t *testing.T) {
	for _, cancelWaitingRetry := range []bool{false, true} {
		name := "cancel creator"
		if cancelWaitingRetry {
			name = "cancel waiting retry"
		}
		t.Run(name, func(t *testing.T) {
			f := newCreationFixture(t)
			retryDB := testdb.Connect(t, f.db)
			retryRepo := orderrepo.NewPostgresOrderRepo(retryDB)
			pid := cancellationBackendPID(t, f.db)
			retryPID := cancellationBackendPID(t, retryDB)
			blocker := gateOrderCreation(t, f.db)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			creatorContext := ctx
			if cancelWaitingRetry {
				creatorContext = context.Background()
			}
			created := make(chan error, 1)
			go func() {
				_, err := f.orders.CreateIdempotent(creatorContext, f.request(), f.staff.ID, "canceled-create", false)
				created <- err
			}()
			waitForDatabaseLock(t, blocker, pid, "advisory")
			if cancelWaitingRetry {
				retried := make(chan error, 1)
				go func() {
					_, err := retryRepo.CreateIdempotent(ctx, f.request(), f.staff.ID, "canceled-create", false)
					retried <- err
				}()
				waitForDatabaseLock(t, blocker, retryPID, "transactionid")
				cancel()
				if err := awaitDatabaseResult(t, retried); !errors.Is(err, context.Canceled) {
					t.Fatalf("blocked retry returned %v", err)
				}
			} else {
				cancel()
				if err := awaitDatabaseResult(t, created); !errors.Is(err, context.Canceled) {
					t.Fatalf("canceled creator returned %v", err)
				}
				assertCreationCounts(t, f.db, 0, 0, 0)
			}
			if err := blocker.Rollback().Error; err != nil {
				t.Fatal(err)
			}
			if cancelWaitingRetry {
				if err := awaitDatabaseResult(t, created); err != nil {
					t.Fatalf("canceling retry canceled the original: %v", err)
				}
			}
			// This uses the canceled pool as well as the same key: it must reconnect
			// to its isolated schema and either create after rollback or replay.
			recoveredRepo := f.orders
			if cancelWaitingRetry {
				recoveredRepo = retryRepo
			}
			if _, err := recoveredRepo.CreateIdempotent(context.Background(), f.request(), f.staff.ID, "canceled-create", false); err != nil {
				t.Fatalf("key or pool did not recover after cancellation: %v", err)
			}
			assertCreationCounts(t, f.db, 1, 2, 1)
		})
	}
}
