package global

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// unmarshalConfig 走与 LoadConfig 相同的 viper/mapstructure 管道，
// 验证「段缺失留 nil、段存在成指针」的语义。
func unmarshalConfig(t *testing.T, yamlSrc string) ServerConfig {
	t.Helper()
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(strings.NewReader(yamlSrc)); err != nil {
		t.Fatalf("读取 yaml 失败: %v", err)
	}
	var cfg ServerConfig
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatalf("Unmarshal 失败: %v", err)
	}
	return cfg
}

func assertMySQLDefaults(t *testing.T, got MySQLConfig) {
	t.Helper()
	want := MySQLConfig{Host: "127.0.0.1", Port: 3306, User: "root", Password: "123456", Database: "agent"}
	if got != want {
		t.Errorf("MySQL 默认值不符: got %+v, want %+v", got, want)
	}
}

func assertRedisDefaults(t *testing.T, got RedisConfig) {
	t.Helper()
	want := RedisConfig{Addr: "localhost:6379", Password: "", DB: 1}
	if got != want {
		t.Errorf("Redis 默认值不符: got %+v, want %+v", got, want)
	}
}

// 路径 1：零值 Config（测试直调 Init、未走 LoadConfig 的场景）。
func TestResolvedZeroValueConfig(t *testing.T) {
	var cfg ServerConfig
	assertMySQLDefaults(t, cfg.ResolvedMySQL())
	assertRedisDefaults(t, cfg.ResolvedRedis())
}

// 路径 2：整段缺失（旧 config.yaml 仅含 model）。
func TestResolvedSectionAbsent(t *testing.T) {
	cfg := unmarshalConfig(t, "model: \"some-model\"\n")
	if cfg.MySQL != nil || cfg.Redis != nil {
		t.Fatalf("段缺失应留 nil: mysql=%v redis=%v", cfg.MySQL, cfg.Redis)
	}
	assertMySQLDefaults(t, cfg.ResolvedMySQL())
	assertRedisDefaults(t, cfg.ResolvedRedis())
}

// 路径 3：段存在但仅部分字段，其余逐项回退；password 未写入视为空。
func TestResolvedPartialSection(t *testing.T) {
	cfg := unmarshalConfig(t, `
mysql:
  host: 10.0.0.5
redis:
  addr: 10.0.0.5:6380
`)
	gotMySQL := cfg.ResolvedMySQL()
	wantMySQL := MySQLConfig{Host: "10.0.0.5", Port: 3306, User: "root", Password: "", Database: "agent"}
	if gotMySQL != wantMySQL {
		t.Errorf("部分字段回退不符: got %+v, want %+v", gotMySQL, wantMySQL)
	}
	gotRedis := cfg.ResolvedRedis()
	wantRedis := RedisConfig{Addr: "10.0.0.5:6380", Password: "", DB: 1}
	if gotRedis != wantRedis {
		t.Errorf("部分字段回退不符: got %+v, want %+v", gotRedis, wantRedis)
	}
}

// 路径 4：段存在且显式空密码，不回退默认密码。
func TestResolvedExplicitEmptyPassword(t *testing.T) {
	cfg := unmarshalConfig(t, `
mysql:
  host: 127.0.0.1
  port: 3306
  user: root
  password: ""
  database: agent
`)
	if got := cfg.ResolvedMySQL(); got.Password != "" {
		t.Errorf("显式空密码不应回退: got %q", got.Password)
	}
}

// 补充：全字段自定义时全部生效。
func TestResolvedFullOverrides(t *testing.T) {
	cfg := unmarshalConfig(t, `
mysql:
  host: db.internal
  port: 3307
  user: app
  password: "p@ss:word"
  database: agent_prod
redis:
  addr: redis.internal:6380
  password: secret
  db: 3
`)
	wantMySQL := MySQLConfig{Host: "db.internal", Port: 3307, User: "app", Password: "p@ss:word", Database: "agent_prod"}
	if got := cfg.ResolvedMySQL(); got != wantMySQL {
		t.Errorf("全字段覆盖不符: got %+v, want %+v", got, wantMySQL)
	}
	wantRedis := RedisConfig{Addr: "redis.internal:6380", Password: "secret", DB: 3}
	if got := cfg.ResolvedRedis(); got != wantRedis {
		t.Errorf("全字段覆盖不符: got %+v, want %+v", got, wantRedis)
	}
}
