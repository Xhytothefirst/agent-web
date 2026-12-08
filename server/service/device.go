package service

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
)

const dewuPackage = "com.shizhuang.duapp"

// ParseAdbDevices 解析 `adb devices` 输出，仅保留 state=device 的 serial。
// offline/unauthorized 等非就绪状态一律排除。
func ParseAdbDevices(output string) []string {
	var serials []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == "device" {
			serials = append(serials, fields[0])
		}
	}
	return serials
}

// IsDewuFocused 依据 dumpsys window 输出判定得物是否为前台焦点应用。
// 必须用 mFocusedApp 而非 mCurrentFocus：通知栏等系统窗口可占据
// mCurrentFocus，而焦点应用仍是得物。
func IsDewuFocused(dumpsysWindow string) bool {
	for _, line := range strings.Split(dumpsysWindow, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "mFocusedApp=") && strings.Contains(line, dewuPackage) {
			return true
		}
	}
	return false
}

// adbCommand 定位 adb 可执行文件；ADB_PATH 覆盖（测试桩用）。
func adbCommand(ctx context.Context, args ...string) *exec.Cmd {
	adb := os.Getenv("ADB_PATH")
	if adb == "" {
		adb = "adb"
	}
	return exec.CommandContext(ctx, adb, args...)
}

func runAdb(ctx context.Context, args ...string) (string, error) {
	cmd := adbCommand(ctx, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("adb %s 失败: %w (stderr=%s)", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.String(), nil
}

// DiscoverDewuDevices 发现已连接（state=device）且得物前台的设备。
// 单台查询失败则跳过该设备（无法确认得物前台），不影响其余设备。
func DiscoverDewuDevices(ctx context.Context) ([]string, error) {
	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := runAdb(listCtx, "devices")
	if err != nil {
		return nil, err
	}
	var devices []string
	for _, serial := range ParseAdbDevices(output) {
		devCtx, devCancel := context.WithTimeout(ctx, 5*time.Second)
		out, err := runAdb(devCtx, "-s", serial, "shell", "dumpsys", "window")
		devCancel()
		if err != nil {
			log.Printf("设备 %s dumpsys 查询失败，跳过: %v", serial, err)
			continue
		}
		if IsDewuFocused(out) {
			devices = append(devices, serial)
		}
	}
	return devices, nil
}
