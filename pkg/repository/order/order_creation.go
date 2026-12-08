package order

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func orderRequestHash(o *models.Order) (string, error) {
	if err := models.ValidateOrderInput(o); err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalidOrder, err)
	}
	type requestedItem struct {
		ProductID uint `json:"productid"`
		Quantity  int  `json:"quantity"`
	}
	request := struct {
		OwnerID uint            `json:"ownerid"`
		Cash    bool            `json:"cash"`
		Items   []requestedItem `json:"items"`
	}{OwnerID: o.OwnerID, Cash: o.PaymentInfo.Cash, Items: make([]requestedItem, 0, len(o.Items))}
	for _, item := range o.Items {
		request.Items = append(request.Items, requestedItem{ProductID: item.ProductID, Quantity: item.Quantity})
	}
	sort.Slice(request.Items, func(i, j int) bool { return request.Items[i].ProductID < request.Items[j].ProductID })
	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:]), nil
}

func (r *PostgresOrderRepo) CreateIdempotent(ctx context.Context, o *models.Order, actorID uint, key string, customer bool) (_ *models.Order, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	if actorID == 0 || !repository.ValidIdempotencyKey(key) {
		return nil, fmt.Errorf("%w: invalid actor or idempotency key", ErrInvalidOrder)
	}
	hash, err := orderRequestHash(o)
	if err != nil {
		return nil, err
	}
	if customer && o.OwnerID != actorID {
		return nil, ErrForbidden
	}
	var saved models.Order
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		creation := models.OrderCreation{ActorID: actorID, Key: key, RequestHash: hash}
		inserted := tx.Omit(clause.Associations).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "actor_id"}, {Name: "key"}}, DoNothing: true,
		}).Create(&creation)
		if inserted.Error != nil {
			return inserted.Error
		}
		if inserted.RowsAffected == 0 {
			// The key and request are immutable. KEY SHARE protects this ledger
			// entry while allowing a concurrent order deletion to null order_id,
			// avoiding the opposite lock order of the deletion's foreign key work.
			if err := tx.Clauses(clause.Locking{Strength: "KEY SHARE"}).Where("actor_id = ? AND key = ?", actorID, key).First(&creation).Error; err != nil {
				return err
			}
			if creation.RequestHash != hash {
				return repository.ErrIdempotencyConflict
			}
			if creation.OrderID == nil {
				return repository.ErrIdempotencyUnavailable
			}
			// All order mutations lock the parent row, so this lock keeps the
			// owner, version, totals, and preloaded lines from different revisions
			// being combined during replay.
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).First(&saved, *creation.OrderID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return repository.ErrIdempotencyUnavailable
				}
				return err
			}
			if customer && saved.OwnerID != actorID {
				return ErrForbidden
			}
			return nil
		}
		// Only the transaction that inserted the key creates an order. A failed
		// write rolls back both the new key and every parent/line change.
		saved = *o
		saved.Model = gorm.Model{}
		saved.Version = 1
		saved.Items = make([]*models.Item, len(o.Items))
		for index, item := range o.Items {
			saved.Items[index] = &models.Item{ProductID: item.ProductID, Quantity: item.Quantity}
		}
		if err := prepare(tx, &saved, nil); err != nil {
			return err
		}
		if err := tx.Create(&saved).Error; err != nil {
			return err
		}
		return tx.Model(&models.OrderCreation{}).Where("actor_id = ? AND key = ?", actorID, key).Update("order_id", saved.ID).Error
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}
