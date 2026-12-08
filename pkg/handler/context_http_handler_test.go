package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	jwtrepo "github.com/tragicpixel/fruitbar/pkg/repository/jwt"
	"gorm.io/gorm"
)

type contextTrace struct {
	t     *testing.T
	want  context.Context
	calls []string
	fail  map[string]error
}

func (trace *contextTrace) record(ctx context.Context, method string) error {
	trace.t.Helper()
	if ctx != trace.want {
		trace.t.Errorf("%s received a different context; request cancellation/deadline was lost", method)
	}
	trace.calls = append(trace.calls, method)
	return trace.fail[method]
}

type contextUserRepo struct {
	repository.User
	trace         *contextTrace
	foundUsername bool
	afterPassword func()
}

func (repo *contextUserRepo) GetByUsername(ctx context.Context, name string) (*models.User, error) {
	if err := repo.trace.record(ctx, "username"); err != nil {
		return nil, err
	}
	if !repo.foundUsername {
		return nil, gorm.ErrRecordNotFound
	}
	return &models.User{Model: gorm.Model{ID: 1}, Name: name, Role: "admin", AuthVersion: 1}, nil
}
func (repo *contextUserRepo) GetByID(ctx context.Context, id uint) (*models.User, error) {
	err := repo.trace.record(ctx, "user read")
	return &models.User{Model: gorm.Model{ID: id}, Name: "admin", Role: "admin", AuthVersion: 1}, err
}
func (repo *contextUserRepo) Fetch(ctx context.Context, _ *repository.PageSeekOptions) ([]*models.User, error) {
	return nil, repo.trace.record(ctx, "user list")
}
func (repo *contextUserRepo) Count(ctx context.Context, _ *repository.PageSeekOptions) (int64, error) {
	return 0, repo.trace.record(ctx, "user count")
}
func (repo *contextUserRepo) LookupAccounts(ctx context.Context, _ *repository.PageSeekOptions, _ *uint) ([]models.AccountOption, int64, error) {
	return []models.AccountOption{}, 0, repo.trace.record(ctx, "accounts")
}
func (repo *contextUserRepo) Create(ctx context.Context, _ *models.User) (uint, error) {
	return 2, repo.trace.record(ctx, "user create")
}
func (repo *contextUserRepo) Update(ctx context.Context, user *models.User, _ []string) (*models.User, error) {
	return user, repo.trace.record(ctx, "user update")
}
func (repo *contextUserRepo) Delete(ctx context.Context, _ uint, _ int64) error {
	return repo.trace.record(ctx, "user delete")
}
func (repo *contextUserRepo) HashPassword(_ *models.User, _ string) error {
	if repo.afterPassword != nil {
		repo.afterPassword()
	}
	return nil
}
func (repo *contextUserRepo) CheckPassword(_ *models.User, _ string) error {
	if repo.afterPassword != nil {
		repo.afterPassword()
	}
	return nil
}

type contextProductRepo struct {
	repository.Product
	trace *contextTrace
}

func (repo *contextProductRepo) GetByID(ctx context.Context, id uint) (*models.Product, error) {
	return &models.Product{Model: gorm.Model{ID: id}}, repo.trace.record(ctx, "product read")
}
func (repo *contextProductRepo) Fetch(ctx context.Context, _ *repository.PageSeekOptions) ([]*models.Product, error) {
	return nil, repo.trace.record(ctx, "product list")
}
func (repo *contextProductRepo) Count(ctx context.Context, _ *repository.PageSeekOptions) (int64, error) {
	return 0, repo.trace.record(ctx, "product count")
}
func (repo *contextProductRepo) Create(ctx context.Context, _ *models.Product) (uint, error) {
	return 2, repo.trace.record(ctx, "product create")
}
func (repo *contextProductRepo) Update(ctx context.Context, product *models.Product, _ []string) (*models.Product, error) {
	return product, repo.trace.record(ctx, "product update")
}
func (repo *contextProductRepo) Delete(ctx context.Context, _ uint, _ int64) error {
	return repo.trace.record(ctx, "product delete")
}

type contextOrderRepo struct {
	repository.Order
	trace *contextTrace
}

func (repo *contextOrderRepo) GetByID(ctx context.Context, id uint) (*models.Order, error) {
	return &models.Order{Model: gorm.Model{ID: id}, OwnerID: 1}, repo.trace.record(ctx, "order read")
}
func (repo *contextOrderRepo) Fetch(ctx context.Context, _ *repository.PageSeekOptions) ([]*models.Order, error) {
	return nil, repo.trace.record(ctx, "order list")
}
func (repo *contextOrderRepo) Count(ctx context.Context, _ *repository.PageSeekOptions) (int64, error) {
	return 0, repo.trace.record(ctx, "order count")
}
func (repo *contextOrderRepo) Create(ctx context.Context, _ *models.Order) (uint, []uint, error) {
	return 2, nil, repo.trace.record(ctx, "order create")
}
func (repo *contextOrderRepo) Update(ctx context.Context, order *models.Order, _ []string, _ ...uint) (*models.Order, error) {
	return order, repo.trace.record(ctx, "order update")
}
func (repo *contextOrderRepo) Delete(ctx context.Context, _ uint, _ int64, _ ...uint) error {
	return repo.trace.record(ctx, "order delete")
}

func TestHandlersPreserveRequestContextAcrossDatabaseOperations(t *testing.T) {
	type requestKey struct{}
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), requestKey{}, "request"), time.Minute)
	defer cancel()
	for _, tc := range []struct {
		name, method, path, body string
		calls                    []string
		status                   int
	}{
		{"user create", "POST", "/users", `{"name":"new","role":"customer","password":"Password1!"}`, []string{"username", "user create", "user read"}, 201},
		{"user read", "GET", "/users?id=2", "", []string{"user read"}, 200},
		{"user list", "GET", "/users", "", []string{"user list", "user count"}, 200},
		{"user update", "PUT", "/users", `{"id":2,"version":1,"name":"new","role":"customer"}`, []string{"username", "user update"}, 200},
		{"user delete", "DELETE", "/users?id=2&version=1", "", []string{"user delete"}, 200},
		{"accounts", "GET", "/users/accounts", "", []string{"accounts"}, 200},
		{"login", "POST", "/users/login", `{"name":"admin","password":"Password1!"}`, []string{"username"}, 200},
		{"authorization", "GET", "/products", "", []string{"user read", "product list", "product count"}, 200},
		{"product create", "POST", "/products", `{"name":"Apple","price":1.25,"numInStock":2}`, []string{"product create"}, 201},
		{"product read", "GET", "/products?id=2", "", []string{"product read"}, 200},
		{"product list", "GET", "/products", "", []string{"product list", "product count"}, 200},
		{"product update", "PUT", "/products", `{"ID":2,"version":1,"name":"Apple","price":1.25,"numInStock":2}`, []string{"product update"}, 200},
		{"product delete", "DELETE", "/products?id=2&version=1", "", []string{"product delete"}, 200},
		{"order create", "POST", "/orders", `{"ownerid":1,"items":[{"productid":2,"quantity":1}],"paymentinfo":{"cash":true}}`, []string{"order create"}, 201},
		{"order read", "GET", "/orders?id=2", "", []string{"order read"}, 200},
		{"order list", "GET", "/orders", "", []string{"order list", "order count"}, 200},
		{"order update", "PUT", "/orders?fields=paymentinfo", `{"ID":2,"version":1,"paymentinfo":{"cash":true}}`, []string{"order read", "order update"}, 200},
		{"order delete", "DELETE", "/orders?id=2&version=1", "", []string{"order delete"}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace := &contextTrace{t: t, want: ctx}
			jwt := jwtrepo.NewJWTRepository()
			users := &User{repo: &contextUserRepo{trace: trace, foundUsername: tc.name == "login"}, jwtRepo: jwt}
			products := &Product{repo: &contextProductRepo{trace: trace}, jwtRepo: jwt}
			orders := &Order{repo: &contextOrderRepo{trace: trace}, jwtRepo: jwt, taxRate: .05}
			handlers := map[string]http.HandlerFunc{
				"user create": users.CreateUser, "user read": users.GetUsers, "user list": users.GetUsers,
				"user update": users.UpdateUser, "user delete": users.DeleteUser, "accounts": users.GetAccounts,
				"login": users.Login, "authorization": users.IsAuthorized(products.GetProducts),
				"product create": products.CreateProduct, "product read": products.GetProducts, "product list": products.GetProducts,
				"product update": products.UpdateProduct, "product delete": products.DeleteProduct,
				"order create": orders.CreateOrder, "order read": orders.GetOrders, "order list": orders.GetOrders,
				"order update": orders.UpdateOrder, "order delete": orders.DeleteOrder,
			}
			request := userTestRequest(t, tc.method, tc.path, tc.body, "admin").WithContext(ctx)
			response := httptest.NewRecorder()
			handlers[tc.name](response, request)
			if response.Code != tc.status || !reflect.DeepEqual(trace.calls, tc.calls) {
				t.Fatalf("status=%d calls=%v, want %d %v; body=%s", response.Code, trace.calls, tc.status, tc.calls, response.Body.String())
			}
		})
	}
}

func assertTimeoutResponse(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	var body struct {
		Error struct {
			Code    int
			Kind    string
			Message string
		}
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusGatewayTimeout || body.Error.Code != http.StatusGatewayTimeout || body.Error.Kind != "timeout" ||
		!strings.Contains(body.Error.Message, "Refresh") || !strings.Contains(body.Error.Message, "whether your changes were saved") ||
		strings.Contains(response.Body.String(), "private query") || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("unsafe or incorrect timeout response: %d %s", response.Code, response.Body.String())
	}
}

func TestAuthenticationDatabaseTimeoutsDoNotBecomeInvalidCredentials(t *testing.T) {
	for _, name := range []string{"login", "authorization"} {
		for _, failure := range []error{context.DeadlineExceeded, fmt.Errorf("private query: %w", context.DeadlineExceeded), errors.Join(gorm.ErrRecordNotFound, context.DeadlineExceeded)} {
			t.Run(name+"/"+failure.Error(), func(t *testing.T) {
				ctx := context.Background()
				trace := &contextTrace{t: t, want: ctx, fail: map[string]error{"username": failure, "user read": failure}}
				h := &User{repo: &contextUserRepo{trace: trace}, jwtRepo: jwtrepo.NewJWTRepository()}
				request := userTestRequest(t, "POST", "/users/login", `{"name":"admin","password":"Password1!"}`, "admin").WithContext(ctx)
				response := httptest.NewRecorder()
				nextCalled := false
				if name == "login" {
					h.Login(response, request)
				} else {
					h.IsAuthorized(func(http.ResponseWriter, *http.Request) { nextCalled = true })(response, request)
				}
				assertTimeoutResponse(t, response)
				if nextCalled || len(trace.calls) != 1 {
					t.Fatal("timed-out authentication advanced or retried")
				}
			})
		}
	}
}

func TestDatabaseTimeoutsStopHandlerWorkWithoutRetryingWrites(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body, failedCall string
		calls                                []string
	}{
		{"create readback", "POST", "/users", `{"name":"new","role":"customer","password":"Password1!"}`, "user read", []string{"username", "user create", "user read"}},
		{"product write", "PUT", "/products", `{"ID":2,"version":1,"name":"Apple","price":1.25}`, "product update", []string{"product update"}},
		{"ownership lookup", "PUT", "/orders?fields=paymentinfo", `{"ID":2,"version":1,"paymentinfo":{"cash":true}}`, "order read", []string{"order read"}},
		{"account picker", "GET", "/users/accounts", "", "accounts", []string{"accounts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			trace := &contextTrace{t: t, want: ctx, fail: map[string]error{tc.failedCall: context.DeadlineExceeded}}
			jwt := jwtrepo.NewJWTRepository()
			users := &User{repo: &contextUserRepo{trace: trace}, jwtRepo: jwt}
			handlers := map[string]http.HandlerFunc{
				"create readback":  users.CreateUser,
				"product write":    (&Product{repo: &contextProductRepo{trace: trace}, jwtRepo: jwt}).UpdateProduct,
				"ownership lookup": (&Order{repo: &contextOrderRepo{trace: trace}, jwtRepo: jwt}).UpdateOrder,
				"account picker":   users.GetAccounts,
			}
			request := userTestRequest(t, tc.method, tc.path, tc.body, "admin").WithContext(ctx)
			response := httptest.NewRecorder()
			handlers[tc.name](response, request)
			assertTimeoutResponse(t, response)
			if !reflect.DeepEqual(trace.calls, tc.calls) {
				t.Fatalf("timed-out work advanced or retried: calls=%v, want %v", trace.calls, tc.calls)
			}
		})
	}
}

func TestRepositoryErrorsKeepTheirExistingMappingUnlessContextStopped(t *testing.T) {
	for _, resource := range []string{"user", "product", "order"} {
		for _, tc := range []struct {
			name   string
			err    error
			status int
		}{
			{"deadline before conflict", errors.Join(repository.ErrConflict, context.DeadlineExceeded), 504},
			{"canceled", fmt.Errorf("private query: %w", context.Canceled), 0},
			{"missing", gorm.ErrRecordNotFound, 404},
			{"conflict", repository.ErrConflict, 409},
			{"unexpected", errors.New("private query failed"), 500},
		} {
			t.Run(resource+"/"+tc.name, func(t *testing.T) {
				response := httptest.NewRecorder()
				request := httptest.NewRequest(http.MethodPut, "/"+resource, nil)
				switch resource {
				case "user":
					writeUserRepoError(response, request, tc.err)
				case "product":
					(&Product{}).writeError(response, request, tc.err)
				case "order":
					(&Order{}).writeError(response, request, tc.err)
				}
				if tc.status == 0 {
					if response.Body.Len() != 0 || len(response.Header()) != 0 {
						t.Fatal("canceled request wrote a response")
					}
				} else if response.Code != tc.status {
					t.Fatalf("status=%d, want %d: %s", response.Code, tc.status, response.Body.String())
				} else if tc.status == 504 {
					assertTimeoutResponse(t, response)
				}
			})
		}
	}
}

type blockingAuthorizationRepo struct {
	repository.User
	started chan struct{}
}

func (repo *blockingAuthorizationRepo) GetByID(ctx context.Context, _ uint) (*models.User, error) {
	close(repo.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestClientCancellationStopsAuthorizationWithoutWritingOrCallingNext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &blockingAuthorizationRepo{started: make(chan struct{})}
	h := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
	request := userTestRequest(t, http.MethodGet, "/products", "", "admin").WithContext(ctx)
	response := httptest.NewRecorder()
	done := make(chan struct{})
	nextCalled := false
	go func() {
		defer close(done)
		h.IsAuthorized(func(http.ResponseWriter, *http.Request) { nextCalled = true })(response, request)
	}()
	select {
	case <-repo.started:
	case <-time.After(time.Second):
		t.Fatal("authorization did not reach the repository")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("request cancellation did not reach the repository")
	}
	if nextCalled || response.Body.Len() != 0 || len(response.Header()) != 0 {
		t.Fatal("canceled authentication wrote a response or called the protected handler")
	}
}

func TestCanceledPasswordWorkDoesNotAdvanceToWriteOrToken(t *testing.T) {
	for _, operation := range []string{"create", "update", "login"} {
		t.Run(operation, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			trace := &contextTrace{t: t, want: ctx}
			repo := &contextUserRepo{trace: trace, afterPassword: cancel, foundUsername: operation == "login"}
			h := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
			request := userTestRequest(t, "POST", "/users", `{"name":"new","role":"customer","password":"Password1!"}`, "admin").WithContext(ctx)
			response := httptest.NewRecorder()
			switch operation {
			case "create":
				h.CreateUser(response, request)
			case "update":
				request = userTestRequest(t, "PUT", "/users", `{"id":2,"version":1,"name":"new","role":"customer","password":"Password1!"}`, "admin").WithContext(ctx)
				h.UpdateUser(response, request)
			case "login":
				request = userTestRequest(t, "POST", "/users/login", `{"name":"admin","password":"Password1!"}`, "admin").WithContext(ctx)
				h.Login(response, request)
			}
			if !reflect.DeepEqual(trace.calls, []string{"username"}) || response.Body.Len() != 0 || len(response.Header()) != 0 {
				t.Fatalf("canceled password work advanced: calls=%v body=%s", trace.calls, response.Body.String())
			}
		})
	}
}
