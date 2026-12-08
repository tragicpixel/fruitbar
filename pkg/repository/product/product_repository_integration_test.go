package product

import (
	"context"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	"testing"
)

func TestProductUpdatesAndCursorOrdering(t *testing.T) {
	db := testdb.Open(t)
	repo := NewPostgresProductRepo(db)
	products := make([]*models.Product, 5)
	for i := range products {
		p := &models.Product{Name: "Apple", Symbol: "🍎", Price: 1.99, NumInStock: 10}
		if _, err := repo.Create(context.Background(), p); err != nil {
			t.Fatal(err)
		}
		products[i] = p
	}
	page, err := repo.Fetch(context.Background(), &repository.PageSeekOptions{Direction: repository.SeekDirectionBefore, StartId: products[4].ID, RecordLimit: 2})
	if err != nil || len(page) != 2 || page[0].ID != products[2].ID || page[1].ID != products[3].ID {
		t.Fatalf("wrong previous page: %+v, %v", page, err)
	}
	p := products[0]
	p.NumInStock = 0
	p.Symbol = ""
	updated, err := repo.Update(context.Background(), p, []string{"numInStock", "symbol"})
	if err != nil || updated.NumInStock != 0 || updated.Symbol != "" || updated.Name != "Apple" {
		t.Fatalf("zero-value update failed: %+v, %v", updated, err)
	}
	if err := db.Exec("ALTER TABLE products ADD CONSTRAINT test_price CHECK (price < 10)").Error; err != nil {
		t.Fatal(err)
	}
	p.Price = 20
	p.Version = updated.Version
	if _, err := repo.Update(context.Background(), p, []string{"price"}); err == nil {
		t.Fatal("database update error was swallowed")
	}
	persisted, err := repo.GetByID(context.Background(), p.ID)
	if err != nil || persisted.Version != updated.Version || persisted.Price != updated.Price {
		t.Fatalf("failed write advanced version or changed price: %v", err)
	}
	if _, err := repo.Update(context.Background(), p, []string{"ID"}); err == nil {
		t.Fatal("accepted non-editable field")
	}
}

func TestProductSearchFiltersCountsAndStableOffsetSort(t *testing.T) {
	db := testdb.Open(t)
	products := []models.Product{
		{Name: "Apple one", Price: 2, NumInStock: 3},
		{Name: "APPLE two", Price: 2, NumInStock: 1},
		{Name: "Apple three", Price: 2, NumInStock: 2},
		{Name: "Banana", Price: 1, NumInStock: 0},
		{Name: "100%_! apple", Price: 5, NumInStock: 0},
		{Name: "100xx apple", Price: 8, NumInStock: 0},
		{Name: `path\apple`, Price: 9, NumInStock: 4},
	}
	if err := db.Create(&products).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresProductRepo(db)
	opts := &repository.PageSeekOptions{Search: "aPpLe", Sort: "price", Order: "asc", Offset: 1, RecordLimit: 2}
	page, err := repo.Fetch(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].ID != products[1].ID || page[1].ID != products[2].ID {
		t.Fatalf("unstable tied-price offset page: %+v", page)
	}
	count, err := repo.Count(context.Background(), opts)
	if err != nil || count != 6 {
		t.Fatalf("filtered count includes paging: %d, %v", count, err)
	}
	opts.Offset = 100
	page, err = repo.Fetch(context.Background(), opts)
	if err != nil || len(page) != 0 {
		t.Fatalf("expected empty later page: %+v, %v", page, err)
	}
	count, err = repo.Count(context.Background(), opts)
	if err != nil || count != 6 {
		t.Fatalf("empty page lost filtered count: %d, %v", count, err)
	}
	for _, query := range []string{"%", "_", "!", "%_!"} {
		page, err := repo.Fetch(context.Background(), &repository.PageSeekOptions{Search: query, RecordLimit: 10})
		if err != nil || len(page) != 1 || page[0].ID != products[4].ID {
			t.Fatalf("query %q treated as SQL pattern: %+v, %v", query, page, err)
		}
	}
	page, err = repo.Fetch(context.Background(), &repository.PageSeekOptions{Search: `\`, RecordLimit: 10})
	if err != nil || len(page) != 1 || page[0].ID != products[6].ID {
		t.Fatalf("literal backslash search failed: %+v, %v", page, err)
	}
	page, err = repo.Fetch(context.Background(), &repository.PageSeekOptions{Search: "%' OR true --", RecordLimit: 10})
	if err != nil || len(page) != 0 {
		t.Fatalf("search was not parameterized: %+v, %v", page, err)
	}
	page, err = repo.Fetch(context.Background(), &repository.PageSeekOptions{Search: "apple", Sort: "stock", Order: "asc", RecordLimit: 3})
	if err != nil || len(page) != 3 || page[0].ID != products[4].ID || page[1].ID != products[5].ID || page[2].ID != products[1].ID {
		t.Fatalf("stock sort or tie-break failed: %+v, %v", page, err)
	}
	legacy := &repository.PageSeekOptions{Search: "apple", Direction: repository.SeekDirectionBefore, StartId: products[2].ID, RecordLimit: 1}
	page, err = repo.Fetch(context.Background(), legacy)
	if err != nil || len(page) != 1 || page[0].ID != products[1].ID {
		t.Fatalf("filtered legacy cursor changed: %+v, %v", page, err)
	}
	count, err = repo.Count(context.Background(), legacy)
	if err != nil || count != 6 {
		t.Fatalf("count retained cursor: %d, %v", count, err)
	}
}
