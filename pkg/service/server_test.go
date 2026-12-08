package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
)

func TestServiceRoutersBoundRequestsAndReleaseTheirContexts(t *testing.T) {
	routers := map[string]*mux.Router{
		"users":    (&UsersService{}).NewUsersServiceRouter(nil),
		"products": (&ProductsService{}).NewProductsServiceRouter(nil),
		"orders":   (&OrdersService{}).NewOrdersServiceRouter(nil),
	}
	for name, router := range routers {
		t.Run(name, func(t *testing.T) {
			var received context.Context
			router.HandleFunc("/deadline-test", func(w http.ResponseWriter, r *http.Request) {
				received = r.Context()
				deadline, ok := received.Deadline()
				if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > requestTimeout {
					t.Errorf("request did not receive the configured deadline: %v, %v", deadline, ok)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/deadline-test", nil)
			router.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusNoContent {
				t.Fatalf("unexpected response: %d", recorder.Code)
			}
			if received == nil || !errors.Is(received.Err(), context.Canceled) {
				t.Fatal("handler context was not released when the request completed")
			}
			if request.Context().Err() != nil {
				t.Fatal("middleware canceled the caller's context")
			}
		})
	}
}

func TestRequestDeadlinePreservesEarlierDeadlineAndContextValues(t *testing.T) {
	type contextKey struct{}
	parent, cancel := context.WithTimeout(context.WithValue(context.Background(), contextKey{}, "request-value"), time.Second)
	defer cancel()
	wantDeadline, _ := parent.Deadline()
	handler := requestDeadline(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deadline, ok := r.Context().Deadline()
		if !ok || !deadline.Equal(wantDeadline) || r.Context().Value(contextKey{}) != "request-value" {
			t.Fatal("middleware replaced the caller's deadline or values")
		}
		cancel()
		select {
		case <-r.Context().Done():
			if !errors.Is(r.Context().Err(), context.Canceled) {
				t.Fatal("caller cancellation changed its cause")
			}
		case <-time.After(time.Second):
			t.Fatal("caller cancellation did not reach the handler")
		}
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil).WithContext(parent))
}

func TestRequestBudgetExpiresWhileHandlerIsRunning(t *testing.T) {
	handler := withRequestDeadline(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			if !errors.Is(r.Context().Err(), context.DeadlineExceeded) {
				t.Fatalf("unexpected cancellation cause: %v", r.Context().Err())
			}
		case <-time.After(time.Second):
			t.Fatal("request budget did not expire")
		}
	}), 10*time.Millisecond)
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}
