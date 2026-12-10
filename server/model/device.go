package model

type DeviceLock struct {
	TaskId   int64  `json:"taskId,omitempty"`
	TaskName string `json:"taskName,omitempty"`
	Since    string `json:"since"`
}

// DeviceOccupancy 是拒绝响应中的占用信息条目。
type DeviceOccupancy struct {
	Serial   string `json:"serial"`
	TaskId   int64  `json:"taskId,omitempty"`
	TaskName string `json:"taskName,omitempty"`
	Since    string `json:"since"`
}
