package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"agent-web/server/global"
)

// lockTestSetup 初始化本机 Redis 并返回带唯一前缀的测试 serial 与清理函数。
// Redis 不可用时跳过（不阻塞无 Redis 环境的纯逻辑测试）。
func lockTestSetup(t *testing.T, n int) ([]string, func()) {
	t.Helper()
	global.InitRedis()
	ctx := context.Background()
	if err := global.Rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("本机 Redis 不可用: %v", err)
	}
	prefix := fmt.Sprintf("gotest-%d-", time.Now().UnixNano())
	serials := make([]string, n)
	for i := range serials {
		serials[i] = fmt.Sprintf("%sser%d", prefix, i)
	}
	cleanup := func() {
		for _, s := range serials {
			global.Rdb.Del(ctx, deviceBusyKey(s))
		}
	}
	cleanup() // 防御性预清理
	return serials, cleanup
}

func TestClaimDeviceNXConcurrency(t *testing.T) {
	serials, cleanup := lockTestSetup(t, 1)
	defer cleanup()
	ctx := context.Background()

	const workers = 20
	var wg sync.WaitGroup
	results := make([]string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			s, err := ClaimDevice(ctx, serials)
			if err != nil {
				t.Errorf("claim error: %v", err)
			}
			results[idx] = s
		}(i)
	}
	wg.Wait()

	wins := 0
	for _, s := range results {
		if s != "" {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("expected exactly 1 winner, got %d", wins)
	}
}

func TestClaimDeviceRandom(t *testing.T) {
	serials, cleanup := lockTestSetup(t, 3)
	defer cleanup()
	ctx := context.Background()

	seen := map[string]bool{}
	for i := 0; i < 40; i++ {
		s, err := ClaimDevice(ctx, serials)
		if err != nil || s == "" {
			t.Fatalf("claim failed: %q err=%v", s, err)
		}
		seen[s] = true
		if err := ReleaseDeviceBySerial(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) < 2 {
		t.Fatalf("expected random spread over >=2 devices, got %v", seen)
	}
}

func TestBackfillDeviceLock(t *testing.T) {
	serials, cleanup := lockTestSetup(t, 1)
	defer cleanup()
	ctx := context.Background()

	s, err := ClaimDevice(ctx, serials)
	if err != nil || s == "" {
		t.Fatalf("claim failed: %v", err)
	}
	raw, _ := global.Rdb.Get(ctx, deviceBusyKey(s)).Bytes()
	var placeholder DeviceLock
	if err := json.Unmarshal(raw, &placeholder); err != nil {
		t.Fatal(err)
	}
	if placeholder.TaskId != 0 || placeholder.Since == "" {
		t.Fatalf("placeholder should have only since: %+v", placeholder)
	}

	if err := BackfillDeviceLock(ctx, s, 42, "价格对比"); err != nil {
		t.Fatal(err)
	}
	raw, _ = global.Rdb.Get(ctx, deviceBusyKey(s)).Bytes()
	var lock DeviceLock
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatal(err)
	}
	if lock.TaskId != 42 || lock.TaskName != "价格对比" || lock.Since != placeholder.Since {
		t.Fatalf("backfill wrong: %+v (placeholder since=%s)", lock, placeholder.Since)
	}
	// 无 TTL
	ttl, err := global.Rdb.TTL(ctx, deviceBusyKey(s)).Result()
	if err != nil || ttl != -1 {
		t.Fatalf("expected no TTL (-1), got %v err=%v", ttl, err)
	}
}

func TestReleaseDeviceByTask(t *testing.T) {
	serials, cleanup := lockTestSetup(t, 2)
	defer cleanup()
	ctx := context.Background()

	for i, taskId := range []int64{99999901, 99999902} {
		s, err := ClaimDevice(ctx, []string{serials[i]})
		if err != nil || s == "" {
			t.Fatalf("claim %d failed: %v", i, err)
		}
		if err := BackfillDeviceLock(ctx, s, taskId, "价格对比"); err != nil {
			t.Fatal(err)
		}
	}

	released, err := ReleaseDeviceByTask(ctx, 99999901)
	if err != nil || !released {
		t.Fatalf("release 99999901: released=%v err=%v", released, err)
	}
	if n, _ := global.Rdb.Exists(ctx, deviceBusyKey(serials[0])).Result(); n != 0 {
		t.Fatal("task 99999901 lock should be gone")
	}
	if n, _ := global.Rdb.Exists(ctx, deviceBusyKey(serials[1])).Result(); n != 1 {
		t.Fatal("task 99999902 lock should remain")
	}
	// 幂等：再释放一次不报错
	released, err = ReleaseDeviceByTask(ctx, 99999901)
	if err != nil || released {
		t.Fatalf("second release: released=%v err=%v", released, err)
	}
}

func TestReleaseDeviceBySerialPlaceholder(t *testing.T) {
	serials, cleanup := lockTestSetup(t, 1)
	defer cleanup()
	ctx := context.Background()

	s, err := ClaimDevice(ctx, serials)
	if err != nil || s == "" {
		t.Fatalf("claim failed: %v", err)
	}
	// 占位锁无 taskId，按 taskId 扫描释放不到
	released, err := ReleaseDeviceByTask(ctx, 99999999)
	if err != nil || released {
		t.Fatalf("placeholder should not match taskId: released=%v err=%v", released, err)
	}
	if err := ReleaseDeviceBySerial(ctx, s); err != nil {
		t.Fatal(err)
	}
	if n, _ := global.Rdb.Exists(ctx, deviceBusyKey(s)).Result(); n != 0 {
		t.Fatal("placeholder lock should be gone after serial release")
	}
}

func TestOccupiedDevices(t *testing.T) {
	serials, cleanup := lockTestSetup(t, 2)
	defer cleanup()
	ctx := context.Background()

	s, err := ClaimDevice(ctx, []string{serials[0]})
	if err != nil || s == "" {
		t.Fatalf("claim failed: %v", err)
	}
	if err := BackfillDeviceLock(ctx, s, 7, "价格对比"); err != nil {
		t.Fatal(err)
	}

	occupied, err := OccupiedDevices(ctx, serials)
	if err != nil {
		t.Fatal(err)
	}
	if len(occupied) != 1 {
		t.Fatalf("expected 1 occupied, got %v", occupied)
	}
	o := occupied[0]
	if o.Serial != serials[0] || o.TaskId != 7 || o.TaskName != "价格对比" || o.Since == "" {
		t.Fatalf("bad occupancy fields: %+v", o)
	}
}
