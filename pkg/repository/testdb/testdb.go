// Package testdb provides isolated schemas for PostgreSQL integration tests.
package testdb

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open creates a unique schema and removes only that schema at test completion.
func Open(t *testing.T) *gorm.DB {
	t.Helper()
	admin := openConnection(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Separate test processes can observe the same clock tick, especially on
	// Windows. Random suffixes keep parallel suites from sharing a schema name.
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal("could not generate an isolated test schema name")
	}
	schema := fmt.Sprintf("fruitbar_test_%d_%x", time.Now().UnixNano(), suffix)
	if err := admin.WithContext(ctx).Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := admin.WithContext(cleanup).Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	})
	db := openConnection(t, schema)
	if err := db.WithContext(ctx).AutoMigrate(&models.User{}, &models.Product{}, &models.Order{}, &models.Item{}, &models.OrderCreation{}); err != nil {
		t.Fatal(err)
	}
	return db
}

// Connect opens another pool in an existing test schema for competing transactions.
func Connect(t *testing.T, existing *gorm.DB) *gorm.DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var schema string
	if err := existing.WithContext(ctx).Raw("SELECT current_schema()").Scan(&schema).Error; err != nil {
		t.Fatal(err)
	}
	if schema == "" {
		t.Fatal("test database has no current schema")
	}
	return openConnection(t, schema)
}

func openConnection(t *testing.T, schema string) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("FRUITBAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FRUITBAR_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test database connection configuration")
	}
	if config.ConnectTimeout == 0 || config.ConnectTimeout > 5*time.Second {
		config.ConnectTimeout = 5 * time.Second
	}
	if schema != "" {
		// Cancellation can discard a driver connection. Every replacement must
		// enter the same isolated schema, rather than falling back to public.
		config.RuntimeParams["search_path"] = schema
	}
	pool := stdlib.OpenDB(*config)
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	t.Cleanup(func() { pool.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("could not connect to the test database")
	}
	return db
}
