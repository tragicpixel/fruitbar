package order

import (
	"context"
	"errors"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	productrepo "github.com/tragicpixel/fruitbar/pkg/repository/product"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
)

func TestOrderTransactionsOwnershipAndPrices(t *testing.T) {
	db := testdb.Open(t)
	owner := models.User{Name: "owner", Password: "hash", Role: "customer"}
	other := models.User{Name: "other", Password: "hash", Role: "customer"}
	for _, u := range []*models.User{&owner, &other} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	product := models.Product{Name: "Apple", Symbol: "🍎", Price: 1.99, NumInStock: 10}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresOrderRepo(db)
	order := &models.Order{OwnerID: owner.ID, TaxRate: .05, PaymentInfo: models.PaymentInfo{Cash: true}, Items: []*models.Item{{ProductID: product.ID, Quantity: 3}}}
	if _, _, err := repo.Create(context.Background(), order); err != nil {
		t.Fatal(err)
	}
	stored, err := repo.GetByID(context.Background(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Total != 6.27 || len(stored.Items) != 1 || stored.Items[0].OrderID != order.ID {
		t.Fatalf("incorrect persisted order: %+v", stored)
	}
	if err := productrepo.NewPostgresProductRepo(db).Delete(context.Background(), product.ID, product.Version); !errors.Is(err, productrepo.ErrInUse) {
		t.Fatalf("expected product-in-use error: %v", err)
	}
	if _, err := repo.Update(context.Background(), order, []string{"paymentinfo"}, other.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ownership bypass: %v", err)
	}
	if err := repo.Delete(context.Background(), order.ID, order.Version, other.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delete ownership bypass: %v", err)
	}
	if err := db.Model(&product).Update("price", 9.99).Error; err != nil {
		t.Fatal(err)
	}
	order.PaymentInfo.Cash = false
	order.Items = []*models.Item{{ProductID: product.ID, Quantity: 2}}
	updated, err := repo.Update(context.Background(), order, []string{"items", "paymentinfo"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Total != 4.18 || updated.PaymentInfo.Cash || len(updated.Items) != 1 || updated.Items[0].UnitPrice != 1.99 {
		t.Fatalf("price snapshot or replacement failed: %+v", updated)
	}
	if err := db.Exec("ALTER TABLE items ADD CONSTRAINT test_quantity CHECK (quantity < 5)").Error; err != nil {
		t.Fatal(err)
	}
	order.Items[0].Quantity = 7
	order.Version = updated.Version
	if _, err := repo.Update(context.Background(), order, []string{"items"}, owner.ID); err == nil {
		t.Fatal("expected item insert failure")
	}
	stored, err = repo.GetByID(context.Background(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != updated.Version || stored.Total != 4.18 || len(stored.Items) != 1 || stored.Items[0].Quantity != 2 || stored.Items[0].ID != updated.Items[0].ID {
		t.Fatalf("failed transaction changed saved order: %+v", stored)
	}
	if err := repo.Delete(context.Background(), order.ID, stored.Version, owner.ID); err != nil {
		t.Fatal(err)
	}
	var items int64
	if err := db.Model(&models.Item{}).Count(&items).Error; err != nil || items != 0 {
		t.Fatalf("orphaned items: %d, %v", items, err)
	}
	if err := productrepo.NewPostgresProductRepo(db).Delete(context.Background(), product.ID, product.Version); err != nil {
		t.Fatal(err)
	}
}

func TestOrderPaginationFiltersOwnerBeforeLimit(t *testing.T) {
	db := testdb.Open(t)
	if err := db.Create(&[]models.User{{Name: "first", Password: "hash", Role: "customer"}, {Name: "second", Password: "hash", Role: "customer"}}).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint{1, 2, 3, 4, 5} {
		o := models.Order{OwnerID: 1}
		if id%2 == 0 {
			o.OwnerID = 2
		}
		o.ID = id
		if err := db.Create(&o).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := NewPostgresOrderRepo(db)
	ownerID := uint(1)
	orders, err := repo.Fetch(context.Background(), &repository.PageSeekOptions{OwnerID: &ownerID, Direction: repository.SeekDirectionBefore, StartId: 6, RecordLimit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 2 || orders[0].ID != 3 || orders[1].ID != 5 {
		t.Fatalf("wrong nearest owner page: %+v", orders)
	}
	count, err := repo.Count(context.Background(), &repository.PageSeekOptions{OwnerID: &ownerID, Direction: repository.SeekDirectionNone})
	if err != nil || count != 3 {
		t.Fatalf("wrong scoped count: %d, %v", count, err)
	}
}

func TestOrderItemReplacementRemovesLinesAndFailedCreateRollsBack(t *testing.T) {
	db := testdb.Open(t)
	u := models.User{Name: "buyer", Password: "hash", Role: "customer"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	a := models.Product{Name: "Apple", Price: 1}
	b := models.Product{Name: "Banana", Price: 2}
	for _, p := range []*models.Product{&a, &b} {
		if err := db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := NewPostgresOrderRepo(db)
	o := &models.Order{OwnerID: u.ID, TaxRate: .05, Items: []*models.Item{{ProductID: a.ID, Quantity: 1}, {ProductID: b.ID, Quantity: 1}}}
	if _, _, err := repo.Create(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	o.Items = []*models.Item{{ProductID: b.ID, Quantity: 2}}
	updated, err := repo.Update(context.Background(), o, []string{"items"}, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Items) != 1 || updated.Items[0].ProductID != b.ID || updated.Total != 4.2 {
		t.Fatalf("removed line survived: %+v", updated)
	}
	if err := db.Exec("ALTER TABLE items ADD CONSTRAINT test_quantity CHECK (quantity < 5)").Error; err != nil {
		t.Fatal(err)
	}
	bad := &models.Order{OwnerID: u.ID, TaxRate: .05, Items: []*models.Item{{ProductID: a.ID, Quantity: 6}}}
	if _, _, err := repo.Create(context.Background(), bad); err == nil {
		t.Fatal("expected failed child insert")
	}
	var orders, items int64
	if err := db.Model(&models.Order{}).Count(&orders).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.Item{}).Count(&items).Error; err != nil {
		t.Fatal(err)
	}
	if orders != 1 || items != 1 {
		t.Fatalf("failed create left rows: orders=%d items=%d", orders, items)
	}
}

func TestOrderOwnerFilterPrecedesOffsetSortAndCount(t *testing.T) {
	db := testdb.Open(t)
	if err := db.Create(&[]models.User{{Name: "first", Password: "hash", Role: "customer"}, {Name: "second", Password: "hash", Role: "customer"}}).Error; err != nil {
		t.Fatal(err)
	}
	orders := []models.Order{
		{OwnerID: 1, Total: 5}, {OwnerID: 2, Total: 100}, {OwnerID: 1, Total: 5},
		{OwnerID: 1, Total: 3}, {OwnerID: 2, Total: 2}, {OwnerID: 1, Total: 9},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresOrderRepo(db)
	owner := uint(1)
	opts := &repository.PageSeekOptions{OwnerID: &owner, Sort: "total", Order: "desc", Offset: 1, RecordLimit: 2}
	page, err := repo.Fetch(context.Background(), opts)
	if err != nil || len(page) != 2 || page[0].ID != orders[0].ID || page[1].ID != orders[2].ID {
		t.Fatalf("owner filter or total ties incorrect: %+v, %v", page, err)
	}
	count, err := repo.Count(context.Background(), opts)
	if err != nil || count != 4 {
		t.Fatalf("wrong owner count: %d, %v", count, err)
	}
	opts.Offset = 100
	page, err = repo.Fetch(context.Background(), opts)
	if err != nil || len(page) != 0 {
		t.Fatalf("expected empty page: %+v, %v", page, err)
	}
	count, err = repo.Count(context.Background(), opts)
	if err != nil || count != 4 {
		t.Fatalf("empty page lost owner count: %d, %v", count, err)
	}
	legacy := &repository.PageSeekOptions{OwnerID: &owner, Direction: repository.SeekDirectionBefore, StartId: orders[5].ID, RecordLimit: 2}
	page, err = repo.Fetch(context.Background(), legacy)
	if err != nil || len(page) != 2 || page[0].ID != orders[2].ID || page[1].ID != orders[3].ID {
		t.Fatalf("owner-scoped previous cursor changed: %+v, %v", page, err)
	}
	count, err = repo.Count(context.Background(), legacy)
	if err != nil || count != 4 {
		t.Fatalf("owner count retained cursor: %d, %v", count, err)
	}
}
