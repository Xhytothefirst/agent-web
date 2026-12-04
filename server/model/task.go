package model

import (
	"time"
)

type Task struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"` // Standard field for the primary key
	Uuid         string    `json:"uuid"`
	Name         string    `json:"name"`         // A regular string field
	DataQuantity uint      `json:"dataQuantity"` // Uses sql.NullString to handle nullable strings
	CreatedAt    time.Time `json:"createdAt"`    // Automatically managed by GORM for creation time
	UpdatedAt    time.Time `json:"updatedAt"`    // Automatically managed by GORM for update time
	Status       string    `json:"status"`       // fields that aren't exported are ignored

}
