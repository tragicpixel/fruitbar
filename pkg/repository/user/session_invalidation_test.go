package user

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
)

func TestSecurityChangesAdvanceSessionRevisionAtomically(t *testing.T) {
	db := testdb.Open(t)
	repo := &PostgresUserRepo{DB: db}
	user := &models.User{Name: "session-owner", Role: "customer", Password: "original-hash", AuthVersion: 99}
	if _, err := repo.Create(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	if user.AuthVersion != 1 {
		t.Fatal("create trusted the supplied session revision")
	}
	steps := []struct {
		name, password, role string
		fields               []string
		want                 int64
	}{
		{"renamed", "ignored-password", "admin", []string{"name"}, 1},
		{"renamed", "", "customer", nil, 1},
		{"renamed", "replacement-hash", "employee", nil, 2},
		{"renamed", "", "customer", []string{"role"}, 3},
		{"renamed", "replacement-hash", "customer", []string{"password"}, 3},
		{"renamed", "second-replacement-hash", "customer", []string{"password"}, 4},
	}
	for _, step := range steps {
		input := *user
		input.Name, input.Password, input.Role = step.name, step.password, step.role
		input.AuthVersion = 123 // Internal callers cannot choose the next session revision either.
		saved, err := repo.Update(context.Background(), &input, step.fields)
		if err != nil || saved.AuthVersion != step.want || saved.Version != user.Version+1 {
			t.Fatalf("update session revision: want %d, got %+v, %v", step.want, saved, err)
		}
		user = saved
	}
	if user.Password != "second-replacement-hash" || user.Role != "customer" {
		t.Fatal("security fields were not stored")
	}
	if err := db.Create(&models.User{Name: "taken", Password: "unused", Role: "customer"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, failure := range []string{"stale", "duplicate", "canceled", "forbidden field"} {
		t.Run(failure, func(t *testing.T) {
			input := *user
			input.Password, input.Role = "must-not-save", "admin"
			ctx := context.Background()
			var fields []string
			switch failure {
			case "stale":
				input.Version--
			case "duplicate":
				input.Name = "taken"
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "forbidden field":
				fields = []string{"auth_version"}
			}
			if _, err := repo.Update(ctx, &input, fields); err == nil {
				t.Fatal("invalid update succeeded")
			}
			persisted, err := repo.GetByID(context.Background(), user.ID)
			if err != nil || !reflect.DeepEqual(user, persisted) {
				t.Fatalf("rejected update changed security state: %v", err)
			}
		})
	}
}

func TestSessionRevisionCannotOverflow(t *testing.T) {
	db := testdb.Open(t)
	repo := &PostgresUserRepo{DB: db}
	user := &models.User{Name: "exhausted", Role: "customer", Password: "original"}
	if _, err := repo.Create(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(user).Update("auth_version", models.MaxVersion).Error; err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"password", "role"} {
		input := *user
		input.Password, input.Role = "replacement", "admin"
		if _, err := repo.Update(context.Background(), &input, []string{field}); !errors.Is(err, repository.ErrConflict) {
			t.Fatalf("exhausted revision allowed %s change: %v", field, err)
		}
	}
	user.Name = "ordinary-edit"
	saved, err := repo.Update(context.Background(), user, []string{"name"})
	if err != nil || saved.AuthVersion != models.MaxVersion || saved.Password != "original" || saved.Role != "customer" {
		t.Fatalf("ordinary edit changed exhausted authentication state: %v", err)
	}
}
