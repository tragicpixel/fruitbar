package product

import (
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
		if _, err := repo.Create(p); err != nil {
			t.Fatal(err)
		}
		products[i] = p
	}
	page, err := repo.Fetch(&repository.PageSeekOptions{Direction: repository.SeekDirectionBefore, StartId: products[4].ID, RecordLimit: 2})
	if err != nil || len(page) != 2 || page[0].ID != products[2].ID || page[1].ID != products[3].ID {
		t.Fatalf("wrong previous page: %+v, %v", page, err)
	}
	p := products[0]
	p.NumInStock = 0
	p.Symbol = ""
	updated, err := repo.Update(p, []string{"numInStock", "symbol"})
	if err != nil || updated.NumInStock != 0 || updated.Symbol != "" || updated.Name != "Apple" {
		t.Fatalf("zero-value update failed: %+v, %v", updated, err)
	}
	if err := db.Exec("ALTER TABLE products ADD CONSTRAINT test_price CHECK (price < 10)").Error; err != nil {
		t.Fatal(err)
	}
	p.Price = 20
	if _, err := repo.Update(p, []string{"price"}); err == nil {
		t.Fatal("database update error was swallowed")
	}
	if _, err := repo.Update(p, []string{"ID"}); err == nil {
		t.Fatal("accepted non-editable field")
	}
}
