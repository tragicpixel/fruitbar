package repository

import (
	"context"

	"github.com/tragicpixel/fruitbar/pkg/models"
)

// Order provides an interface for performing operations on a repository of orders.
type Order interface {
	// Count returns the count of all the orders based on the supplied seek options.
	Count(ctx context.Context, seek *PageSeekOptions) (count int64, err error)
	// Fetch returns the orders in the repository matching the supplied seek options.
	Fetch(ctx context.Context, seekOptions *PageSeekOptions) ([]*models.Order, error)
	// Exists determines if an order with the supplied id exists.
	Exists(ctx context.Context, id uint) (bool, error)
	// GetByID returns the order with the supplied id, if it exists.
	GetByID(ctx context.Context, id uint) (*models.Order, error)
	// Create creates a new order and returns the ID of the newly created product.
	Create(ctx context.Context, u *models.Order) (orderId uint, itemIds []uint, err error)
	// CreateIdempotent atomically binds an actor's key to one normalized request
	// and order. Retries return that order's current authorized representation.
	CreateIdempotent(ctx context.Context, u *models.Order, actorID uint, key string, customer bool) (*models.Order, error)
	// Update updates an existing order in the repository. Returns the updated order.
	Update(ctx context.Context, u *models.Order, fields []string, ownerID ...uint) (*models.Order, error)
	// Delete removes the supplied order only if its stored version still matches.
	Delete(ctx context.Context, id uint, version int64, ownerID ...uint) error
}
