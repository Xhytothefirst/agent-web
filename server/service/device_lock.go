package service

import (
	"agent-web/server/model"
	"context"
	"errors"
	"math/rand"
	"time"

	"agent-web/server/global"
)

const deviceBusyPrefix = "device_busy:"

func deviceBusyKey(serial string) string {
	return deviceBusyPrefix + serial
}

// DeviceLock 是 device_busy:<serial> 的值。抢占时先写占位值（仅 Since），
// 任务行创建后回填 TaskId/TaskName。无 TTL，仅显式释放。

// OccupiedDevices 返回给定 serial 中已被占用的设备及其锁信息。
func OccupiedDevices(ctx context.Context, serials []string) ([]model.DeviceOccupancy, error) {
	var occupied []model.DeviceOccupancy
	for _, serial := range serials {
		val, ok := global.DeviceCache.GetIfPresent(deviceBusyKey(serial))
		if !ok {
			continue
		}
		occupied = append(occupied, model.DeviceOccupancy{
			Serial:   serial,
			TaskId:   val.TaskId,
			TaskName: val.TaskName,
			Since:    val.Since,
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
	for _, serial := range shuffled {
		_, ok := global.DeviceCache.SetIfAbsent(deviceBusyKey(serial), model.DeviceLock{Since: time.Now().Format(time.RFC3339)})
		if ok {
			return serial, nil
		}
		return "", errors.New("设备已占用")
	}
	return "", nil
}

// BackfillDeviceLock 任务行创建后回填锁值，保留抢占时的 since。
func BackfillDeviceLock(ctx context.Context, serial string, taskId int64, taskName string) error {
	key := deviceBusyKey(serial)

	val, ok := global.DeviceCache.GetIfPresent(key)
	if !ok {
		return errors.New("设备未占用")
	}
	val.TaskId = taskId
	val.TaskName = taskName
	_, ok = global.DeviceCache.Set(key, val)
	if !ok {
		return errors.New("设备占用失败")
	}
	return nil
}

// ReleaseDeviceByTask 按 taskId 扫描 device_busy:* 匹配后删除。
// 设备数为物理手机数（个位数），扫描成本可忽略。返回是否释放了锁。
func ReleaseDeviceByTask(ctx context.Context, taskId int64) (bool, error) {
	allDevices := global.DeviceCache.All()
	for key, val := range allDevices {
		if val.TaskId == taskId {
			global.DeviceCache.Invalidate(key)
			return true, nil
		}
	}
	return false, errors.New("未占用设备")
}

// ReleaseDeviceBySerial 按 serial 直删（人工兜底与事务失败补偿用）。DEL 幂等。
func ReleaseDeviceBySerial(ctx context.Context, serial string) error {
	_, ok := global.DeviceCache.Invalidate(deviceBusyKey(serial))
	if !ok {
		return errors.New("未占用设备")
	}
	return nil
}
