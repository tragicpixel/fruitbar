package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	jwtrepo "github.com/tragicpixel/fruitbar/pkg/repository/jwt"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
	jwtutils "github.com/tragicpixel/fruitbar/pkg/utils/jwt"
	"gorm.io/gorm"
)

type userHandlerRepo struct {
	repository.User
	stored    models.User
	duplicate *models.User
	updated   *models.User
	hashed    bool
	deleted   bool
	deleteErr error
}

func (r *userHandlerRepo) GetByUsername(_ context.Context, name string) (*models.User, error) {
	if r.duplicate != nil && r.duplicate.Name == name {
		return r.duplicate, nil
	}
	if r.stored.Name == name {
		return &r.stored, nil
	}
	return nil, gorm.ErrRecordNotFound
}
func (r *userHandlerRepo) GetByID(_ context.Context, id uint) (*models.User, error) {
	if id != r.stored.ID {
		return nil, gorm.ErrRecordNotFound
	}
	return &r.stored, nil
}
func (r *userHandlerRepo) Update(_ context.Context, user *models.User, fields []string) (*models.User, error) {
	copy := *user
	r.updated = &copy
	persisted := r.stored
	for _, field := range fields {
		switch field {
		case "name":
			persisted.Name = user.Name
		case "role":
			persisted.Role = user.Role
		case "password":
			if user.Password != "" {
				persisted.Password = user.Password
			}
		}
	}
	r.stored = persisted
	return &persisted, nil
}
func (r *userHandlerRepo) HashPassword(user *models.User, password string) error {
	r.hashed = true
	user.Password = "hash:" + password
	return nil
}
func (r *userHandlerRepo) Delete(_ context.Context, id uint, _ int64) error {
	r.deleted = true
	return r.deleteErr
}
func (r *userHandlerRepo) Create(_ context.Context, user *models.User) (uint, error) {
	r.stored = *user
	r.stored.ID = 10
	r.stored.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return r.stored.ID, nil
}

func userTestRequest(t *testing.T, method, url, body, role string) *http.Request {
	t.Helper()
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("FRUITBAR_JWT_EXPIRATION_HOURS", "")
	config, err := jwtutils.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwtrepo.NewJWTRepository().GenerateToken(&config, &models.User{Model: gorm.Model{ID: 1}, Name: "admin", Role: role, AuthVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, url, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	return request
}

func TestUserUpdatePreservesBlankPasswordAndReturnsPersistedUser(t *testing.T) {
	repo := &userHandlerRepo{stored: models.User{Model: gorm.Model{ID: 2, CreatedAt: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)}, Name: "old", Role: "customer", Password: "existing-private-hash"}}
	handler := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
	recorder := httptest.NewRecorder()
	handler.UpdateUser(recorder, userTestRequest(t, "PUT", "/users", `{"id":2,"version":1,"name":"new","password":"","role":"customer"}`, "admin"))
	if recorder.Code != 200 {
		t.Fatalf("update failed: %d %s", recorder.Code, recorder.Body.String())
	}
	if repo.hashed || repo.updated == nil || repo.updated.Password != "" || repo.stored.Password != "existing-private-hash" {
		t.Fatal("blank password must not replace the existing hash")
	}
	if strings.Contains(recorder.Body.String(), "password") || strings.Contains(recorder.Body.String(), "private-hash") {
		t.Fatal("response leaked credentials")
	}
	var response struct {
		Data []models.User `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Data) != 1 || response.Data[0].Name != "new" || response.Data[0].CreatedAt.IsZero() {
		t.Fatalf("not persisted representation: %+v", response)
	}
}

func TestUserMutationGuards(t *testing.T) {
	for _, tc := range []struct {
		name, url, body, role string
		status                int
	}{
		{"customer cannot grant self admin", "/users", `{"id":1,"name":"customer","role":"admin"}`, "customer", 403},
		{"unknown selected field", "/users?fields=role,ID", `{"id":2,"version":1,"role":"admin"}`, "admin", 400},
		{"version is not editable", "/users?fields=version", `{"id":2,"version":1}`, "admin", 400},
		{"session version is not editable", "/users?fields=auth_version", `{"id":2,"version":1}`, "admin", 400},
		{"session version is not an input field", "/users", `{"id":2,"version":1,"auth_version":1}`, "admin", 400},
		{"unknown body field", "/users", `{"id":2,"name":"new","role":"admin","CreatedAt":"2020-01-01T00:00:00Z"}`, "admin", 400},
		{"zero id", "/users", `{"id":0,"name":"new","role":"admin"}`, "admin", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &userHandlerRepo{}
			handler := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
			recorder := httptest.NewRecorder()
			handler.UpdateUser(recorder, userTestRequest(t, "PUT", tc.url, tc.body, tc.role))
			if recorder.Code != tc.status || repo.updated != nil {
				t.Fatalf("guard failed: %d %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestUserCreateReturnsNoPasswordAndDuplicateIsConflict(t *testing.T) {
	repo := &userHandlerRepo{}
	handler := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
	recorder := httptest.NewRecorder()
	handler.CreateUser(recorder, userTestRequest(t, "POST", "/users", `{"name":"new","password":"password1!","role":"customer"}`, "admin"))
	if recorder.Code != 201 || strings.Contains(recorder.Body.String(), "password") || !strings.Contains(recorder.Body.String(), `"ID":10`) {
		t.Fatalf("invalid create response: %d %s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	handler.CreateUser(recorder, userTestRequest(t, "POST", "/users", `{"name":"new","password":"password1!","role":"customer"}`, "admin"))
	if recorder.Code != 409 {
		t.Fatalf("duplicate status: %d", recorder.Code)
	}
}

func TestUserDeleteConflictAndSelfGuard(t *testing.T) {
	repo := &userHandlerRepo{deleteErr: userrepo.ErrUserHasOrders}
	handler := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
	recorder := httptest.NewRecorder()
	handler.DeleteUser(recorder, userTestRequest(t, "DELETE", "/users?id=2&version=1", "", "admin"))
	if recorder.Code != 409 {
		t.Fatalf("owning user delete status: %d", recorder.Code)
	}
	repo.deleted = false
	recorder = httptest.NewRecorder()
	handler.DeleteUser(recorder, userTestRequest(t, "DELETE", "/users?id=1", "", "admin"))
	if recorder.Code != 403 || repo.deleted {
		t.Fatal("self-delete reached repository")
	}
}

func TestAuthorizationRejectsDeletedAndRoleChangedAccounts(t *testing.T) {
	for _, stored := range []models.User{{Model: gorm.Model{ID: 2}, Role: "admin"}, {Model: gorm.Model{ID: 1}, Role: "customer"}} {
		repo := &userHandlerRepo{stored: stored}
		handler := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
		called := false
		recorder := httptest.NewRecorder()
		handler.IsAuthorized(func(w http.ResponseWriter, r *http.Request) { called = true })(recorder, userTestRequest(t, "GET", "/users", "", "admin"))
		if recorder.Code != 401 || called {
			t.Fatal("stale token authorized")
		}
	}
}

func TestRepositoryFailureDoesNotLeakCredentials(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeUserRepoError(recorder, httptest.NewRequest(http.MethodGet, "/users", nil), errors.New("query contained password hash secret"))
	if recorder.Code != 500 || strings.Contains(recorder.Body.String(), "secret") {
		t.Fatal("database detail leaked")
	}
}
