// Package migrate applies the embedded PostgreSQL migrations without resetting data.
package migrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tragicpixel/fruitbar/database"
)

const advisoryLockKey int64 = 0x6672756974626172 // "fruitbar"

type migration struct {
	version  int64
	name     string
	sql      string
	checksum string
}

// Up atomically applies pending migrations. Concurrent callers are serialized by
// a PostgreSQL transaction-scoped advisory lock, released even after a failure.
func Up(ctx context.Context, db *sql.DB) error {
	return up(ctx, db, database.Migrations)
}

func up(ctx context.Context, db *sql.DB, files fs.FS) error {
	migrations, err := loadMigrations(files)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}
	defer tx.Rollback()
	// Bound waiting even for callers without a context deadline. The command also
	// has an overall deadline so connecting, migration work, and commit are bounded.
	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '10s'; SET LOCAL statement_timeout = '60s'"); err != nil {
		return fmt.Errorf("set migration timeouts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", advisoryLockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	if err := selectMigrationSchema(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT PRIMARY KEY CHECK (version > 0),
		name TEXT NOT NULL,
		checksum TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("create migration history: %w", err)
	}
	rows, err := tx.QueryContext(ctx, "SELECT version, name, checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return fmt.Errorf("read migration history: %w", err)
	}
	var applied int
	for rows.Next() {
		var version int64
		var name, checksum string
		if err := rows.Scan(&version, &name, &checksum); err != nil {
			rows.Close()
			return fmt.Errorf("read migration history: %w", err)
		}
		if applied >= len(migrations) || version != migrations[applied].version {
			rows.Close()
			return fmt.Errorf("migration history has an unknown or out-of-order version %d; use the matching application version", version)
		}
		if name != migrations[applied].name || checksum != migrations[applied].checksum {
			rows.Close()
			return fmt.Errorf("applied migration %04d differs from the embedded migration; applied files must not be changed", version)
		}
		applied++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("read migration history: %w", err)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if applied == 0 {
		var tableCount int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'
			AND table_name IN ('users', 'products', 'orders', 'items')`).Scan(&tableCount); err != nil {
			return fmt.Errorf("inspect existing schema: %w", err)
		}
		if tableCount != 0 {
			if tableCount != 4 {
				return fmt.Errorf("existing database has a partial Fruitbar schema; no migrations were applied")
			}
			if err := validateLegacy(ctx, tx); err != nil {
				return fmt.Errorf("existing database is not the supported pre-migration demo schema: %w", err)
			}
			// Only register the known schema: do not execute its seed inserts again.
			if err := recordMigration(ctx, tx, migrations[0]); err != nil {
				return err
			}
			applied = 1
		}
	}
	for _, m := range migrations[applied:] {
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("apply migration %04d_%s: %w", m.version, m.name, err)
		}
		if err := recordMigration(ctx, tx, m); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}

func recordMigration(ctx context.Context, tx *sql.Tx, m migration) error {
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations(version, name, checksum) VALUES ($1, $2, $3)", m.version, m.name, m.checksum); err != nil {
		return fmt.Errorf("record migration %04d: %w", m.version, err)
	}
	return nil
}

func loadMigrations(files fs.FS) ([]migration, error) {
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return nil, fmt.Errorf("list migrations: %w", err)
	}
	pattern := regexp.MustCompile(`^migrations/([0-9]{4})_([a-z0-9_]+)\.sql$`)
	var migrations []migration
	for _, filename := range names {
		parts := pattern.FindStringSubmatch(filename)
		if parts == nil {
			return nil, fmt.Errorf("invalid migration filename %q", filename)
		}
		version, _ := strconv.ParseInt(parts[1], 10, 64)
		data, err := fs.ReadFile(files, filename)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", filename, err)
		}
		// A checkout with Windows line endings must match the same migration on Linux.
		source := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
		if source == "" {
			return nil, fmt.Errorf("migration %s is empty", filename)
		}
		migrations = append(migrations, migration{version, parts[2], source, fmt.Sprintf("%x", sha256.Sum256([]byte(source)))})
	}
	sort.Slice(migrations, func(i, j int) bool { return migrations[i].version < migrations[j].version })
	if len(migrations) == 0 {
		return nil, fmt.Errorf("no embedded migrations found")
	}
	for i, m := range migrations {
		if m.version != int64(i+1) {
			return nil, fmt.Errorf("migrations must start at 0001 and have consecutive versions")
		}
	}
	return migrations, nil
}
