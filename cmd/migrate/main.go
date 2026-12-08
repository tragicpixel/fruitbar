// The migrate command applies pending schema changes before starting the APIs.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	pgdriver "github.com/tragicpixel/fruitbar/pkg/driver/postgres"
	"github.com/tragicpixel/fruitbar/pkg/migrate"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Database migrations are up to date.")
}

func run() error {
	config, err := pgdriver.NewPostgresConnectionConfigFromEnv()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	connection, err := pgdriver.OpenConnection(config)
	if err != nil {
		// Connection errors can contain a DSN. Keep credentials out of console logs.
		return fmt.Errorf("database connection failed; check FRUITBAR_DB_* configuration and database readiness")
	}
	pool, err := connection.Postgres.DB()
	if err != nil {
		return fmt.Errorf("obtain database connection: %w", err)
	}
	defer pool.Close()
	return migrate.Up(ctx, pool)
}
