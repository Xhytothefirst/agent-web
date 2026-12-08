package service

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseAdbDevices(t *testing.T) {
	output := "List of devices attached\n" +
		"10AF8E0TMK0040M\tdevice\n" +
		"emulator-5554\toffline\n" +
		"XYZ123\tunauthorized\n" +
		"\n" +
		"SER9   device\n"
	got := ParseAdbDevices(output)
	want := []string{"10AF8E0TMK0040M", "SER9"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseAdbDevicesEmpty(t *testing.T) {
	if got := ParseAdbDevices("List of devices attached\n\n"); len(got) != 0 {
		t.Fatalf("expected empty, got %v", got)
	}
}

func TestIsDewuFocused(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want bool
	}{
		{
			name: "通知栏遮挡但得物仍是焦点应用",
			out: "  mCurrentFocus=Window{com.android.systemui:2bb6c86 u0 NotificationShade type=2040 }\n" +
				"  mFocusedApp=ActivityRecord{d735c13 u0 com.shizhuang.duapp/.modules.rn.NewMiniReactActivity t592 d0}\n",
			want: true,
		},
		{
			name: "得物正常前台",
			out:  "  mCurrentFocus=Window{com.shizhuang.duapp/.MainActivity}\n  mFocusedApp=ActivityRecord{com.shizhuang.duapp/.MainActivity}\n",
			want: true,
		},
		{
			name: "其他应用前台",
			out:  "  mFocusedApp=ActivityRecord{com.other.app/.Main}\n",
			want: false,
		},
		{
			name: "焦点应用为空",
			out:  "  mCurrentFocus=null\n  mFocusedApp=null\n",
			want: false,
		},
		{
			name: "仅 mCurrentFocus 含得物不算",
			out:  "  mCurrentFocus=Window{com.shizhuang.duapp/.MainActivity}\n  mFocusedApp=ActivityRecord{com.other.app/.Main}\n",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsDewuFocused(tc.out); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// stubAdb 用 /bin/sh 桩脚本模拟 adb：devices 返回固定列表，
// dumpsys window 按 serial 返回不同前台状态；SER4 查询失败。
func stubAdb(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "devices" ]; then
  printf 'List of devices attached\nSER1\tdevice\nSER2\tdevice\nSER3\toffline\nSER4\tdevice\n'
  exit 0
fi
if [ "$1" = "-s" ] && [ "$2" = "SER1" ]; then
  printf '  mCurrentFocus=Window{com.android.systemui NotificationShade}\n  mFocusedApp=ActivityRecord{com.shizhuang.duapp/.Main}\n'
  exit 0
fi
if [ "$1" = "-s" ] && [ "$2" = "SER2" ]; then
  printf '  mFocusedApp=ActivityRecord{com.other.app/.Main}\n'
  exit 0
fi
exit 1
`
	path := filepath.Join(dir, "adb")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADB_PATH", path)
}

func TestDiscoverDewuDevices(t *testing.T) {
	stubAdb(t)
	got, err := DiscoverDewuDevices(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// SER1 得物前台（通知栏遮挡不影响）；SER2 其他应用；SER3 offline；SER4 查询失败跳过
	want := []string{"SER1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
