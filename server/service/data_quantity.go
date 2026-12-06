package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// DewuDataQuantity 对应 dewu skill 脚本 count_data.py 的 stdout JSON。
// 脚本只读、仅依赖 Python 标准库，采集进行中也可安全调用。
type DewuDataQuantity struct {
	Ok        bool   `json:"ok"`
	Error     string `json:"error"`
	ErrorKind string `json:"error_kind"`

	GeneratedAt string         `json:"generated_at"`
	Source      map[string]any `json:"source"`

	// DataQuantity 源表数据行数（每行一个货号），即 Task.DataQuantity。
	DataQuantity         uint           `json:"data_quantity"`
	SKUCount             *uint          `json:"sku_count"`
	UniqueSKUCount       *uint          `json:"unique_sku_count"`
	MissingSKURows       *uint          `json:"missing_sku_rows"`
	DuplicateSKURows     *uint          `json:"duplicate_sku_rows"`
	TotalQuantity        *int64         `json:"total_quantity"`
	MissingQuantityRows  *uint          `json:"missing_quantity_rows"`
	SizeEntryCount       *uint          `json:"size_entry_count"`
	SizeQuantitySum      *int64         `json:"size_quantity_sum"`
	UnparsableSizeRows   *uint          `json:"unparsable_size_rows"`
	QuantityMismatchRows *uint          `json:"quantity_mismatch_rows"`
	ColumnsUsed          map[string]any `json:"columns_used"`
	Warnings             []string       `json:"warnings"`

	Progress *DewuProgress `json:"progress"`
	Profit   *DewuProfit   `json:"profit"`
}

// DewuProgress 采集进度（dewu_price_results.json checkpoint）。
type DewuProgress struct {
	Queried           uint            `json:"queried"`
	Completed         uint            `json:"completed"`
	Remaining         uint            `json:"remaining"`
	RetryableErrors   uint            `json:"retryable_errors"`
	StatusCounts      map[string]uint `json:"status_counts"`
	SizePriceEntries  uint            `json:"size_price_entries"`
	PricedSizeEntries uint            `json:"priced_size_entries"`
	NullPriceEntries  uint            `json:"null_price_entries"`
}

// DewuProfit 利润汇总统计（profit_data.json），仅覆盖已定价部分。
type DewuProfit struct {
	SummaryRows       uint    `json:"summary_rows"`
	DetailRows        uint    `json:"detail_rows"`
	PricedQuantity    int64   `json:"priced_quantity"`
	UnpricedQuantity  int64   `json:"unpriced_quantity"`
	TotalProfitPriced float64 `json:"total_profit_priced"`
}

// dewuCountCommand 定位 skill 脚本与解释器。
// DEWU_SCRIPTS_DIR 覆盖脚本目录（默认 ~/.agents/skills/dewu/scripts）；
// DEWU_PYTHON 覆盖解释器（默认优先 skill 自带 venv，其次 python3）。
func dewuCountCommand(ctx context.Context, args ...string) *exec.Cmd {
	scriptsDir := os.Getenv("DEWU_SCRIPTS_DIR")
	if scriptsDir == "" {
		scriptsDir = filepath.Join("skills", "scripts")
	}
	python := os.Getenv("DEWU_PYTHON")
	if python == "" {
		venvPython := filepath.Join(scriptsDir, ".venv", "bin", "python")
		if _, err := os.Stat(venvPython); err == nil {
			python = venvPython
		} else {
			python = "python3"
		}
	}
	script := filepath.Join(scriptsDir, "count_data.py")
	return exec.CommandContext(ctx, python, append([]string{script}, args...)...)
}

func runCountData(ctx context.Context, args ...string) (*DewuDataQuantity, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := dewuCountCommand(ctx, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	// 脚本约定：成功或失败都向 stdout 输出 JSON。
	var out DewuDataQuantity
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return nil, fmt.Errorf("数据量统计输出解析失败: %w (run=%v, stderr=%s)", err, runErr, stderr.String())
	}
	if !out.Ok {
		return nil, fmt.Errorf("数据量统计失败: %s", out.Error)
	}
	if runErr != nil {
		return nil, fmt.Errorf("数据量统计脚本退出异常: %w (stderr=%s)", runErr, stderr.String())
	}
	return &out, nil
}

// CountDataQuantity 统计上传 xlsx 的数据量（任务创建时调用）。
func CountDataQuantity(ctx context.Context, xlsxPath string) (*DewuDataQuantity, error) {
	return runCountData(ctx, "--input", xlsxPath)
}

// CountWorkspaceData 统计任务工作目录：数据量 + 采集进度 + 利润汇总。
func CountWorkspaceData(ctx context.Context, workspace string) (*DewuDataQuantity, error) {
	return runCountData(ctx, "--workspace", workspace)
}
