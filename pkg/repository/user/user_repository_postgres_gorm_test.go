package user

import (
	"context"
	"errors"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	"gorm.io/gorm"
)

func TestUserUpdatePreservesPasswordAndReturnsPersistedFields(t *testing.T) {
	db := testdb.Open(t)
	repo := &PostgresUserRepo{DB: db}
	user := models.User{Name: "before", Role: "customer", Password: "existing-hash"}
	if _, err := repo.Create(context.Background(), &user); err != nil {
		t.Fatal(err)
	}
	changed := models.User{Model: gorm.Model{ID: user.ID}, Version: user.Version, Name: "after", Role: "employee"}
	saved, err := repo.Update(context.Background(), &changed, nil)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Name != "after" || saved.Role != "employee" || saved.Password != "existing-hash" || saved.CreatedAt.IsZero() {
		t.Fatalf("bad persisted user: id=%d name=%q role=%q", saved.ID, saved.Name, saved.Role)
	}
	// Invalid fields must fail even when the repository is called without a handler.
	if _, err := repo.Update(context.Background(), &changed, []string{"id"}); err == nil {
		t.Fatal("unexpected field accepted")
	}
	// A database error must propagate instead of returning the earlier nil lookup error.
	if err := db.Exec("ALTER TABLE users ADD CONSTRAINT reject_admin CHECK (role <> 'admin')").Error; err != nil {
		t.Fatal(err)
	}
	changed.Role = "admin"
	changed.Version = saved.Version
	if _, err := repo.Update(context.Background(), &changed, []string{"role"}); err == nil {
		t.Fatal("database rejection was swallowed")
	}
	saved, err = repo.GetByID(context.Background(), user.ID)
	if err != nil || saved.Role != "employee" || saved.Version != changed.Version {
		t.Fatalf("failed update modified user: %v", err)
	}
}

func TestDuplicateUserNamesAndOwnedOrders(t *testing.T) {
	db := testdb.Open(t)
	repo := &PostgresUserRepo{DB: db}
	owner := models.User{Name: "owner", Role: "customer", Password: "hash"}
	other := models.User{Name: "other", Role: "customer", Password: "hash"}
	if _, err := repo.Create(context.Background(), &owner); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(context.Background(), &other); err != nil {
		t.Fatal(err)
	}
	duplicate := models.User{Name: "owner", Role: "customer", Password: "hash"}
	if _, err := repo.Create(context.Background(), &duplicate); !errors.Is(err, ErrUsernameExists) {
		t.Fatalf("duplicate insert error: %v", err)
	}
	other.Name = owner.Name
	if _, err := repo.Update(context.Background(), &other, []string{"name"}); !errors.Is(err, ErrUsernameExists) {
		t.Fatalf("duplicate rename error: %v", err)
	}
	order := models.Order{OwnerID: owner.ID}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(context.Background(), owner.ID, owner.Version); !errors.Is(err, ErrUserHasOrders) {
		t.Fatalf("owned orders not protected: %v", err)
	}
	if _, err := repo.GetByID(context.Background(), owner.ID); err != nil {
		t.Fatalf("protected owner was removed: %v", err)
	}
	if err := repo.Delete(context.Background(), other.ID, other.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetByID(context.Background(), other.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unreferenced user not deleted: %v", err)
	}
}

func TestUserPaginationReturnsNearestRowsInStableOrder(t *testing.T) {
	db := testdb.Open(t)
	repo := &PostgresUserRepo{DB: db}
	users := []models.User{
		{Name: "a", Role: "customer"}, {Name: "b", Role: "customer"}, {Name: "c", Role: "customer"}, {Name: "d", Role: "customer"}, {Name: "e", Role: "customer"},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(context.Background(), users[1].ID, users[1].Version); err != nil {
		t.Fatal(err)
	}
	page, err := repo.Fetch(context.Background(), &repository.PageSeekOptions{Direction: repository.SeekDirectionBefore, StartId: users[4].ID, RecordLimit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].ID != users[2].ID || page[1].ID != users[3].ID {
		t.Fatal("backward page did not return nearest previous rows in ascending order")
	}
	page, err = repo.Fetch(context.Background(), &repository.PageSeekOptions{Direction: repository.SeekDirectionAfter, StartId: users[2].ID, RecordLimit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].ID != users[3].ID || page[1].ID != users[4].ID {
		t.Fatal("forward page out of order")
	}
}

func TestUserSearchRoleFilterAndStableOffsetSort(t *testing.T) {
	db := testdb.Open(t)
	users := []models.User{
		{Name: "Alice", Role: "customer"}, {Name: "ALIceEmployee", Role: "employee"},
		{Name: "ALI%_!", Role: "customer"}, {Name: "Bob", Role: "customer"},
		{Name: "AliOther", Role: "customer"}, {Name: "AliceAdmin", Role: "admin"},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresUserRepo(db)
	opts := &repository.PageSeekOptions{Search: "aLI", Role: "customer", Sort: "role", Order: "desc", Offset: 1, RecordLimit: 2}
	page, err := repo.Fetch(context.Background(), opts)
	if err != nil || len(page) != 2 || page[0].ID != users[2].ID || page[1].ID != users[4].ID {
		t.Fatalf("role filter or stable tie ordering failed: %+v, %v", page, err)
	}
	count, err := repo.Count(context.Background(), opts)
	if err != nil || count != 3 {
		t.Fatalf("wrong filtered count: %d, %v", count, err)
	}
	page, err = repo.Fetch(context.Background(), &repository.PageSeekOptions{Search: "%_!", Role: "customer", RecordLimit: 10})
	if err != nil || len(page) != 1 || page[0].ID != users[2].ID {
		t.Fatalf("literal user search failed: %+v, %v", page, err)
	}
	opts.Direction, opts.StartId = repository.SeekDirectionAfter, users[5].ID
	count, err = repo.Count(context.Background(), opts)
	if err != nil || count != 3 {
		t.Fatalf("count did not ignore paging: %d, %v", count, err)
	}
}
