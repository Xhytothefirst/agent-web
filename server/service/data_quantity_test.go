package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubScripts 用 /bin/sh 执行桩脚本，验证 exec/JSON 解析约定，不依赖 Python。
func stubScripts(t *testing.T, scriptBody string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "count_data.py"), []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEWU_SCRIPTS_DIR", dir)
	t.Setenv("DEWU_PYTHON", "/bin/sh")
	return dir
}

func TestCountDataQuantitySuccess(t *testing.T) {
	stubScripts(t, `echo '{"ok":true,"data_quantity":4626,"sku_count":4626,"total_quantity":165049,"warnings":["w1"],"progress":{"queried":3,"completed":2,"remaining":4624,"retryable_errors":1,"status_counts":{"matched":1}}}'
`)
	got, err := CountDataQuantity(context.Background(), "/tmp/库存.xlsx")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.DataQuantity != 4626 || got.TotalQuantity == nil || *got.TotalQuantity != 165049 {
		t.Fatalf("bad counts: %+v", got)
	}
	if got.Progress == nil || got.Progress.Completed != 2 || got.Progress.StatusCounts["matched"] != 1 {
		t.Fatalf("bad progress: %+v", got.Progress)
	}
	if len(got.Warnings) != 1 || got.Warnings[0] != "w1" {
		t.Fatalf("bad warnings: %+v", got.Warnings)
	}
}

func TestCountDataQuantityPassesArgs(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	stubScripts(t, `echo "$@" > "`+argsFile+`"
echo '{"ok":true,"data_quantity":1}'
`)
	if _, err := CountWorkspaceData(context.Background(), "/tmp/ws"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != "--workspace /tmp/ws" {
		t.Fatalf("unexpected args: %q", data)
	}
}

func TestCountDataQuantityScriptError(t *testing.T) {
	stubScripts(t, `echo '{"ok":false,"error":"文件不存在：/tmp/nope.xlsx","error_kind":"not_found"}'
exit 2
`)
	_, err := CountDataQuantity(context.Background(), "/tmp/nope.xlsx")
	if err == nil || !strings.Contains(err.Error(), "文件不存在") {
		t.Fatalf("expected script error surfaced, got: %v", err)
	}
}

func TestCountDataQuantityBadOutput(t *testing.T) {
	stubScripts(t, `echo 'not json'`)
	_, err := CountDataQuantity(context.Background(), "/tmp/x.xlsx")
	if err == nil || !strings.Contains(err.Error(), "解析失败") {
		t.Fatalf("expected parse error, got: %v", err)
	}
}
