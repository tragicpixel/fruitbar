package repository_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	orderrepo "github.com/tragicpixel/fruitbar/pkg/repository/order"
	productrepo "github.com/tragicpixel/fruitbar/pkg/repository/product"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestStaleEditsPreserveProductsUsersAndOrderItems(t *testing.T) {
	db := testdb.Open(t)
	users, products, orders := userrepo.NewPostgresUserRepo(db), productrepo.NewPostgresProductRepo(db), orderrepo.NewPostgresOrderRepo(db)
	u := &models.User{Name: "version-owner", Role: "customer", Version: 77}
	if err := users.HashPassword(u, "OriginalPass1!"); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Create(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	p := &models.Product{Name: "Apple", Price: 1.25, NumInStock: 10, Version: 88}
	if _, err := products.Create(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	o := &models.Order{OwnerID: u.ID, Version: 99, TaxRate: .05, PaymentInfo: models.PaymentInfo{Cash: true}, Items: []*models.Item{{ProductID: p.ID, Quantity: 2}}}
	if _, _, err := orders.Create(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if u.Version != 1 || p.Version != 1 || o.Version != 1 {
		t.Fatal("creation trusted a client-supplied version")
	}

	staleProduct := *p
	p.Price, p.NumInStock = 2.25, 0
	winnerProduct, err := products.Update(context.Background(), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	staleProduct.Price = 9
	if _, err := products.Update(context.Background(), &staleProduct, nil); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("stale product update: %v", err)
	}
	savedProduct, err := products.GetByID(context.Background(), p.ID)
	if err != nil || savedProduct.Version != 2 || savedProduct.Price != 2.25 || savedProduct.NumInStock != 0 || !savedProduct.UpdatedAt.Equal(winnerProduct.UpdatedAt) {
		t.Fatalf("stale product changed persisted state: %v", err)
	}

	staleUser := *u
	u.Name = "updated-owner"
	if err := users.HashPassword(u, "WinningPass2!"); err != nil {
		t.Fatal(err)
	}
	winnerUser, err := users.Update(context.Background(), u, nil)
	if err != nil {
		t.Fatal(err)
	}
	staleUser.Name, staleUser.Role = "stale-owner", "admin"
	if err := users.HashPassword(&staleUser, "RejectedPass3!"); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Update(context.Background(), &staleUser, nil); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("stale user update: %v", err)
	}
	savedUser, err := users.GetByID(context.Background(), u.ID)
	if err != nil || savedUser.Version != 2 || savedUser.Name != "updated-owner" || savedUser.Role != "customer" || savedUser.Password != winnerUser.Password || !savedUser.UpdatedAt.Equal(winnerUser.UpdatedAt) {
		t.Fatalf("stale user changed persisted state: %v", err)
	}
	if users.CheckPassword(savedUser, "WinningPass2!") != nil || users.CheckPassword(savedUser, "RejectedPass3!") == nil {
		t.Fatal("stale update replaced the password")
	}

	staleOrder := *o
	staleOrder.Items = []*models.Item{{ProductID: p.ID, Quantity: 9}}
	o.Items = []*models.Item{{ProductID: p.ID, Quantity: 3}}
	o.PaymentInfo.Cash = false
	winnerOrder, err := orders.Update(context.Background(), o, nil, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := orders.Update(context.Background(), &staleOrder, nil, u.ID); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("stale order update: %v", err)
	}
	savedOrder, err := orders.GetByID(context.Background(), o.ID)
	if err != nil || savedOrder.Version != 2 || savedOrder.Total != 3.94 || savedOrder.PaymentInfo.Cash || len(savedOrder.Items) != 1 || savedOrder.Items[0].Quantity != 3 || savedOrder.Items[0].ID != winnerOrder.Items[0].ID || !savedOrder.UpdatedAt.Equal(winnerOrder.UpdatedAt) {
		t.Fatalf("stale order changed parent or replaced items: %v", err)
	}
	var itemCount int64
	if err := db.Model(&models.Item{}).Where("order_id = ?", o.ID).Count(&itemCount).Error; err != nil || itemCount != 1 {
		t.Fatalf("stale update left extra items: %d, %v", itemCount, err)
	}
	for resource, remove := range map[string]func() error{
		"product": func() error { return products.Delete(context.Background(), p.ID, staleProduct.Version) },
		"user":    func() error { return users.Delete(context.Background(), u.ID, staleUser.Version) },
		"order":   func() error { return orders.Delete(context.Background(), o.ID, staleOrder.Version, u.ID) },
	} {
		if err := remove(); !errors.Is(err, repository.ErrConflict) {
			t.Fatalf("stale %s deletion: %v", resource, err)
		}
	}
	afterProduct, err := products.GetByID(context.Background(), p.ID)
	if err != nil || !reflect.DeepEqual(afterProduct, savedProduct) {
		t.Fatalf("stale delete changed product: %v", err)
	}
	afterUser, err := users.GetByID(context.Background(), u.ID)
	if err != nil || !reflect.DeepEqual(afterUser, savedUser) {
		t.Fatalf("stale delete changed account or password: %v", err)
	}
	afterOrder, err := orders.GetByID(context.Background(), o.ID)
	if err != nil || !reflect.DeepEqual(afterOrder, savedOrder) {
		t.Fatalf("stale delete changed order or items: %v", err)
	}
	for _, remove := range []func() error{
		func() error { return orders.Delete(context.Background(), o.ID, savedOrder.Version, u.ID) },
		func() error { return products.Delete(context.Background(), p.ID, savedProduct.Version) },
		func() error { return users.Delete(context.Background(), u.ID, savedUser.Version) },
	} {
		if err := remove(); err != nil {
			t.Fatalf("delete after reloading current version: %v", err)
		}
	}
	if err := db.Model(&models.Item{}).Where("order_id = ?", o.ID).Count(&itemCount).Error; err != nil || itemCount != 0 {
		t.Fatalf("successful deletion left orphan items: %d, %v", itemCount, err)
	}
}

func TestConcurrentProductEditorsCannotBothSaveTheSameVersion(t *testing.T) {
	db := testdb.Open(t)
	var schema string
	if err := db.Raw("SELECT current_schema()").Scan(&schema).Error; err != nil {
		t.Fatal(err)
	}
	// A second pool exercises competing row locks; testdb's first pool has one connection.
	second, err := gorm.Open(postgres.Open(os.Getenv("FRUITBAR_TEST_DATABASE_URL")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := second.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	t.Cleanup(func() { pool.Close() })
	if err := second.Exec("SET search_path TO " + schema).Error; err != nil {
		t.Fatal(err)
	}
	firstRepo, secondRepo := productrepo.NewPostgresProductRepo(db), productrepo.NewPostgresProductRepo(second)
	p := &models.Product{Name: "Concurrent", Price: 1}
	if _, err := firstRepo.Create(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	first, other := *p, *p
	first.Price, other.Price = 2, 3
	start, results := make(chan struct{}), make(chan error, 2)
	go func() {
		<-start
		_, err := firstRepo.Update(context.Background(), &first, []string{"price"})
		results <- err
	}()
	go func() {
		<-start
		_, err := secondRepo.Update(context.Background(), &other, []string{"price"})
		results <- err
	}()
	close(start)
	successes, conflicts := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, repository.ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("unexpected concurrent update error: %v", err)
		}
	}
	stored, err := firstRepo.GetByID(context.Background(), p.ID)
	if err != nil || successes != 1 || conflicts != 1 || stored.Version != 2 || (stored.Price != 2 && stored.Price != 3) {
		t.Fatalf("same-version writers both saved: successes=%d conflicts=%d err=%v", successes, conflicts, err)
	}
}

func TestVersionBoundariesRejectInvalidAndExhaustedWrites(t *testing.T) {
	db := testdb.Open(t)
	repo := productrepo.NewPostgresProductRepo(db)
	p := &models.Product{Name: "Boundary", Price: 1}
	if _, err := repo.Create(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	for _, version := range []int64{0, -1, models.MaxVersion + 1} {
		p.Version = version
		if _, err := repo.Update(context.Background(), p, []string{"price"}); err == nil {
			t.Fatalf("accepted version %d", version)
		}
	}
	if err := db.Model(&models.Product{}).Where("id = ?", p.ID).Update("version", models.MaxVersion).Error; err != nil {
		t.Fatal(err)
	}
	p.Version = models.MaxVersion
	if _, err := repo.Update(context.Background(), p, []string{"price"}); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("exhausted counter was incremented: %v", err)
	}
	stored, err := repo.GetByID(context.Background(), p.ID)
	if err != nil || stored.Version != models.MaxVersion {
		t.Fatalf("counter overflowed: %v", err)
	}
}
