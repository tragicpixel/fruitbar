package repository

import (
	"context"

	"github.com/tragicpixel/fruitbar/pkg/models"
)

// Product provides an interface for performing operations on a repository of products.
type Product interface {
	// Count returns the count of all the records matching the supplied seek options.
	Count(ctx context.Context, seek *PageSeekOptions) (count int64, err error)
	// Fetch returns the products in the repository matching the supplied seek options.
	Fetch(ctx context.Context, pageSeekOptions *PageSeekOptions) ([]*models.Product, error)
	// Exists determines if a product with the supplied id exists.
	Exists(ctx context.Context, id uint) (bool, error)
	// GetByID returns the product with the supplied id, if it exists.
	GetByID(ctx context.Context, id uint) (*models.Product, error)
	// Create creates a new product and returns the ID of the newly created product.
	Create(ctx context.Context, p *models.Product) (uint, error)
	// Update updates an existing product in the repository and returns the updated product.
	Update(ctx context.Context, p *models.Product, fields []string) (*models.Product, error)
	// Delete removes the supplied product only if its stored version still matches.
	Delete(ctx context.Context, id uint, version int64) error
}
