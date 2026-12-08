package service

import (
	"context"
	"encoding/json"
	"math/rand"
	"time"

	"agent-web/server/global"

	"github.com/redis/go-redis/v9"
)

const deviceBusyPrefix = "device_busy:"

func deviceBusyKey(serial string) string {
	return deviceBusyPrefix + serial
}

// DeviceLock 是 device_busy:<serial> 的值。抢占时先写占位值（仅 Since），
// 任务行创建后回填 TaskId/TaskName。无 TTL，仅显式释放。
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

// OccupiedDevices 返回给定 serial 中已被占用的设备及其锁信息。
func OccupiedDevices(ctx context.Context, serials []string) ([]DeviceOccupancy, error) {
	var occupied []DeviceOccupancy
	for _, serial := range serials {
		raw, err := global.Rdb.Get(ctx, deviceBusyKey(serial)).Bytes()
		if err == redis.Nil {
			continue
		}
		if err != nil {
			return nil, err
		}
		var lock DeviceLock
		if err := json.Unmarshal(raw, &lock); err != nil {
			continue
		}
		occupied = append(occupied, DeviceOccupancy{
			Serial:   serial,
			TaskId:   lock.TaskId,
			TaskName: lock.TaskName,
			Since:    lock.Since,
		})
	}
	return occupied, nil
}

// ClaimDevice 在空闲设备中随机打乱后逐台 SET NX 抢占（占位值仅含 since）。
// 返回抢到的 serial；全部竞争失败返回 ""。并发抢占同一台仅一个成功。
func ClaimDevice(ctx context.Context, serials []string) (string, error) {
	shuffled := append([]string(nil), serials...)
	rand.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})
	value, err := json.Marshal(DeviceLock{Since: time.Now().Format(time.RFC3339)})
	if err != nil {
		return "", err
	}
	for _, serial := range shuffled {
		ok, err := global.Rdb.SetNX(ctx, deviceBusyKey(serial), value, 0).Result()
		if err != nil {
			return "", err
		}
		if ok {
			return serial, nil
		}
	}
	return "", nil
}

// BackfillDeviceLock 任务行创建后回填锁值，保留抢占时的 since。
func BackfillDeviceLock(ctx context.Context, serial string, taskId int64, taskName string) error {
	key := deviceBusyKey(serial)
	raw, err := global.Rdb.Get(ctx, key).Bytes()
	if err != nil {
		return err
	}
	var lock DeviceLock
	if err := json.Unmarshal(raw, &lock); err != nil {
		return err
	}
	lock.TaskId = taskId
	lock.TaskName = taskName
	value, err := json.Marshal(lock)
	if err != nil {
		return err
	}
	return global.Rdb.Set(ctx, key, value, 0).Err()
}

// ReleaseDeviceByTask 按 taskId 扫描 device_busy:* 匹配后删除。
// 设备数为物理手机数（个位数），扫描成本可忽略。返回是否释放了锁。
func ReleaseDeviceByTask(ctx context.Context, taskId int64) (bool, error) {
	var cursor uint64
	for {
		keys, next, err := global.Rdb.Scan(ctx, cursor, deviceBusyPrefix+"*", 100).Result()
		if err != nil {
			return false, err
		}
		for _, key := range keys {
			raw, err := global.Rdb.Get(ctx, key).Bytes()
			if err == redis.Nil {
				continue
			}
			if err != nil {
				return false, err
			}
			var lock DeviceLock
			if json.Unmarshal(raw, &lock) != nil {
				continue
			}
			if lock.TaskId == taskId {
				if err := global.Rdb.Del(ctx, key).Err(); err != nil {
					return false, err
				}
				return true, nil
			}
		}
		if next == 0 {
			break
		}
		cursor = next
	}
	return false, nil
}

// ReleaseDeviceBySerial 按 serial 直删（人工兜底与事务失败补偿用）。DEL 幂等。
func ReleaseDeviceBySerial(ctx context.Context, serial string) error {
	return global.Rdb.Del(ctx, deviceBusyKey(serial)).Err()
}
