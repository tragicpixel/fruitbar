package repository

import (
	"context"

	"github.com/tragicpixel/fruitbar/pkg/models"
)

// User provides an interface for performing operations on a repository of user accounts.
type User interface {
	// LookupAccounts returns account labels and their matching count. A non-nil
	// accountID restricts both the count and page to that account before filtering.
	LookupAccounts(ctx context.Context, seek *PageSeekOptions, accountID *uint) ([]models.AccountOption, int64, error)
	// Count returns the count of all the records matching the supplied seek options.
	Count(ctx context.Context, seek *PageSeekOptions) (count int64, err error)
	// Fetch returns the users in the repository matching the supplied seek options.
	Fetch(ctx context.Context, pageSeekOptions *PageSeekOptions) ([]*models.User, error)
	// Exists determines if a user with the supplied id exists.
	Exists(ctx context.Context, id uint) (bool, error)
	// GetByID finds and returns an individual user with the supplied id. Returns nil on error.
	GetByID(ctx context.Context, id uint) (*models.User, error)
	// GetByID finds and returns an individual user with the supplied username. Returns nil on error.
	GetByUsername(ctx context.Context, uname string) (*models.User, error)
	// Create creates a new user and places it in the repository. Returns the ID of the newly created user, -1 on error.
	Create(ctx context.Context, u *models.User) (uint, error)
	// Update updates an existing user in the repository. Returns nil on error.
	Update(ctx context.Context, u *models.User, fields []string) (*models.User, error)
	// Delete removes an existing user with the supplied id from the repository. Returns true on success, false on error.
	Delete(ctx context.Context, id uint) error
	// HashPassword hashes the supplied password and updates the supplied user's password to the hashed version.
	HashPassword(u *models.User, pass string) error
	// CheckPassword checks if the supplied user's *hashed* password matches the supplied raw (plain text) password.
	CheckPassword(u *models.User, rawPass string) error
}
