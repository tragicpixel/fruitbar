// Package database contains the immutable SQL migrations embedded in the migrator.
package database

import "embed"

// Migrations is shared by the migration command and its integration tests.
//
//go:embed migrations/*.sql
var Migrations embed.FS
