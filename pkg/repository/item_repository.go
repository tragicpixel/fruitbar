package repository

import (
	"context"

	"github.com/tragicpixel/fruitbar/pkg/models"
)

// Order provides an interface for performing operations on a repoistory of orders.
type Item interface {
	// Count returns the count of all the records matching the supplied seek options.
	Count(ctx context.Context, seek *PageSeekOptions) (count int64, err error)
	// Fetch returns the records in the repository matching the supplied seek options.
	Fetch(ctx context.Context, pageSeekOptions *PageSeekOptions) ([]*models.Item, error)
	// Exists determines if an item with the supplied id exists.
	Exists(ctx context.Context, id uint) (bool, error)
	// GetByID returns the item with the supplied id, if it exists.
	GetByID(ctx context.Context, id uint) (*models.Item, error)
	// GetByOrderID returns an array of all the items in the repository with the supplied order id.
	GetByOrderID(ctx context.Context, id uint) ([]*models.Item, error)
	// GetByOrderID returns an array of all the items in the repository with the supplied product id.
	GetByProductID(ctx context.Context, id uint) ([]*models.Item, error)
	// Create creates a new record and returns its ID.
	Create(ctx context.Context, i *models.Item) (uint, error)
	// Update updates an existing product in the repository and returns the updated record.
	Update(ctx context.Context, i *models.Item, fields []string) (*models.Item, error)
	// Delete removes the record with the supplied id from the repository.
	Delete(ctx context.Context, id uint) error
}
