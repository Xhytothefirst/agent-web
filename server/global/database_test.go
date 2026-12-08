package global

import (
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
)

// 特殊字符密码（含 @/:）生成的 DSN 必须可被驱动正确解析回原值。
func TestBuildMySQLDSNSpecialCharPassword(t *testing.T) {
	cfg := MySQLConfig{Host: "127.0.0.1", Port: 3306, User: "root", Password: "p@ss:word", Database: "agent"}
	parsed, err := mysqldriver.ParseDSN(buildMySQLDSN(cfg))
	if err != nil {
		t.Fatalf("DSN 解析失败: %v", err)
	}
	if parsed.Passwd != cfg.Password {
		t.Errorf("密码往返不符: got %q, want %q", parsed.Passwd, cfg.Password)
	}
	if parsed.User != cfg.User || parsed.Addr != "127.0.0.1:3306" || parsed.DBName != cfg.Database {
		t.Errorf("连接字段不符: %+v", parsed)
	}
}

// 功能性参数固定携带，不依赖任何用户配置。
func TestBuildMySQLDSNFunctionalParams(t *testing.T) {
	cfg := MySQLConfig{Host: "db.internal", Port: 3307, User: "app", Password: "secret", Database: "agent_prod"}
	dsn := buildMySQLDSN(cfg)
	parsed, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("DSN 解析失败: %v", err)
	}
	if parsed.Net != "tcp" {
		t.Errorf("Net 应为 tcp: %q", parsed.Net)
	}
	if !parsed.ParseTime {
		t.Error("ParseTime 应固定为 true")
	}
	if parsed.Loc != time.Local {
		t.Errorf("Loc 应为 time.Local: %v", parsed.Loc)
	}
	// charset 被 ParseDSN 收进驱动内部字段，不在 Params map 里，直接断言 DSN 串
	if !strings.Contains(dsn, "charset=utf8mb4") {
		t.Errorf("charset 应固定为 utf8mb4: %s", dsn)
	}
}
