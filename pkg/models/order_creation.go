package models

import "time"

// OrderCreation records one actor's create request for the lifetime of the demo.
// A nil OrderID remains a tombstone after deletion so retries cannot recreate it.
type OrderCreation struct {
	ActorID     uint      `gorm:"primaryKey;autoIncrement:false"`
	Key         string    `gorm:"primaryKey;type:text"`
	RequestHash string    `gorm:"type:text;not null"`
	OrderID     *uint     `gorm:"index"`
	CreatedAt   time.Time `gorm:"not null;default:CURRENT_TIMESTAMP"`
	Actor       *User     `gorm:"foreignKey:ActorID;constraint:OnDelete:CASCADE" json:"-"`
	Order       *Order    `gorm:"foreignKey:OrderID;constraint:OnDelete:SET NULL" json:"-"`
}
