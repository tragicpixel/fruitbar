// Package testdb provides isolated schemas for PostgreSQL integration tests.
package testdb

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open creates a unique schema and removes only that schema at test completion.
func Open(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("FRUITBAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FRUITBAR_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	schema := fmt.Sprintf("fruitbar_test_%d", time.Now().UnixNano())
	if err := db.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		pool.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
		pool.Close()
	})
	if err := db.Exec("SET search_path TO " + schema).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Product{}, &models.Order{}, &models.Item{}); err != nil {
		t.Fatal(err)
	}
	return db
}
