package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tragicpixel/fruitbar/pkg/driver"
	pgdriver "github.com/tragicpixel/fruitbar/pkg/driver/postgres"
	jsonutils "github.com/tragicpixel/fruitbar/pkg/utils/json"
	jwtutils "github.com/tragicpixel/fruitbar/pkg/utils/jwt"
	"github.com/tragicpixel/fruitbar/pkg/utils/log"
)

// StartupConfig validates required environment before any service starts listening.
func StartupConfig() (*pgdriver.PostgresConnectionConfig, error) {
	if err := log.SetupLogger(log.LoggerConfig{Level: log.InfoLevel, Format: log.JSONFormat, WriteToStdOut: true}); err != nil {
		return nil, err
	}
	if _, err := jwtutils.LoadConfig(); err != nil {
		return nil, err
	}
	return pgdriver.NewPostgresConnectionConfigFromEnv()
}

// requestTimeout leaves time to return an error before the browser's ten-second timeout.
const requestTimeout = 8 * time.Second

// requestDeadline wraps route handlers before authorization so their database
// calls share one budget instead of restarting it at each repository boundary.
func requestDeadline(next http.Handler) http.Handler {
	return withRequestDeadline(next, requestTimeout)
}

func withRequestDeadline(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Serve sets HTTP connection timeouts and drains in-flight requests during shutdown.
// Each service router supplies the request context deadline before authorization.
func Serve(port int, handler http.Handler) error {
	server := &http.Server{Addr: fmt.Sprintf(":%d", port), Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopped := make(chan struct{})
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := server.Shutdown(shutdown); err != nil {
				_ = server.Close()
			}
		case <-stopped:
		}
	}()
	log.Info("Server listening at port ", port)
	err := server.ListenAndServe()
	close(stopped)
	<-drained
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func checkHealth(db *driver.DB, w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	sqlDB, err := db.Postgres.DB()
	if err == nil {
		err = sqlDB.PingContext(ctx)
	}
	if err != nil {
		jsonutils.WriteResponse(w, http.StatusServiceUnavailable, map[string]bool{"ok": false})
		return
	}
	jsonutils.WriteResponse(w, http.StatusOK, map[string]bool{"ok": true})
}
