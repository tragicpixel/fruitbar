package postgres

import (
	"fmt"
	"net/url"
	"time"

	"github.com/tragicpixel/fruitbar/pkg/driver"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ConnectionURL escapes credentials and includes the configured host and port.
func ConnectionURL(config *PostgresConnectionConfig) string {
	u := url.URL{Scheme: "postgres", Host: config.Host + ":" + config.Port, Path: config.Database, User: url.UserPassword(config.Username, config.Password)}
	q := u.Query()
	sslMode := config.SSLMode
	if sslMode == "" {
		sslMode = "disable"
	}
	q.Set("sslmode", sslMode)
	q.Set("connect_timeout", "3")
	u.RawQuery = q.Encode()
	return u.String()
}

// OpenConnection waits briefly for local database readiness without logging credentials.
func OpenConnection(config *PostgresConnectionConfig) (*driver.DB, error) {
	if config == nil {
		return nil, fmt.Errorf("database configuration is required")
	}
	var conn *gorm.DB
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		conn, err = gorm.Open(postgres.Open(ConnectionURL(config)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err == nil {
			sqlDB, dbErr := conn.DB()
			if dbErr != nil {
				return nil, dbErr
			}
			sqlDB.SetMaxOpenConns(10)
			sqlDB.SetMaxIdleConns(5)
			sqlDB.SetConnMaxLifetime(30 * time.Minute)
			return &driver.DB{Postgres: conn}, nil
		}
		if attempt < 4 {
			time.Sleep(500 * time.Millisecond)
		}
	}
	return nil, fmt.Errorf("database connection failed: %w", err)
}

// SetupTables checks schema presence. Runtime services never drop or recreate tables.
// Apply database/create_and_init.sql explicitly when creating a new demo database.
func SetupTables(db *driver.DB, object interface{}, init bool) error {
	if !db.Postgres.Migrator().HasTable(object) {
		return fmt.Errorf("database schema is missing; initialize a fresh database with database/create_and_init.sql")
	}
	statement := &gorm.Statement{DB: db.Postgres}
	if err := statement.Parse(object); err != nil {
		return err
	}
	for _, column := range statement.Schema.DBNames {
		if !db.Postgres.Migrator().HasColumn(object, column) {
			return fmt.Errorf("database schema is outdated: %s.%s is missing; use a fresh demo database", statement.Schema.Table, column)
		}
	}
	return nil
}
