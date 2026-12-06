package model

import "encoding/json"

type Task struct {
	ID           int64      `gorm:"primaryKey;autoIncrement" json:"id"` // Standard field for the primary key
	Uuid         string     `json:"uuid"`
	Name         string     `json:"name"`         // A regular string field
	DataQuantity uint       `json:"dataQuantity"` // Uses sql.NullString to handle nullable strings
	CreatedAt    LocalTime  `json:"createdAt"`    // Automatically managed by GORM for creation time
	UpdatedAt    LocalTime  `json:"updatedAt"`    // Automatically managed by GORM for update time
	Status       string     `json:"status"`       // fields that aren't exported are ignored
	Result       *CodexTask `gorm:"serializer:json" json:"result"`
}

type CacheTask struct {
	Current uint `json:"current"`
	Total   uint `json:"total"`
}
type TaskResp struct {
	ID           int64      `gorm:"primaryKey;autoIncrement" json:"id"` // Standard field for the primary key
	Uuid         string     `json:"uuid"`
	Name         string     `json:"name"`         // A regular string field
	DataQuantity uint       `json:"dataQuantity"` // Uses sql.NullString to handle nullable strings
	CreatedAt    LocalTime  `json:"createdAt"`    // Automatically managed by GORM for creation time
	UpdatedAt    LocalTime  `json:"updatedAt"`    // Automatically managed by GORM for update time
	Status       string     `json:"status"`       // fields that aren't exported are ignored
	Progress     *CacheTask `json:"progress"`
}

type TaskProgress struct {
	Current uint `json:"current"`
	Total   uint `json:"total"`
}

// 写入时自动调用
func (u CacheTask) MarshalBinary() ([]byte, error) {
	return json.Marshal(u)
}

// 读取 Scan 时自动调用
func (u *CacheTask) UnmarshalBinary(data []byte) error {
	return json.Unmarshal(data, u)
}
