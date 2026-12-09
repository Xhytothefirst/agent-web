package global

import (
	"fmt"
	"os"

	"github.com/spf13/viper"
)

type MySQLConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	Database string `mapstructure:"database"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Username string `mapstructure:"Username"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type ServerConfig struct {
	Model string       `mapstructure:"model"`
	MySQL *MySQLConfig `mapstructure:"mysql"`
	Redis *RedisConfig `mapstructure:"redis"`
}

var Config ServerConfig

// 内置默认值：与配置化之前的硬编码连接参数完全一致。
// 配置段整体缺失（或零值 Config）时整套回退到这里，保证旧 config.yaml 与直调 Init 的测试兼容。
const (
	defaultMySQLHost     = "127.0.0.1"
	defaultMySQLPort     = 3306
	defaultMySQLUser     = "root"
	defaultMySQLPassword = "123456"
	defaultMySQLDatabase = "agent"

	defaultRedisAddr = "localhost:6379"
	defaultRedisDB   = 1
)

// ResolvedMySQL 返回补齐默认值后的 MySQL 连接参数。
// 段缺失（nil）→ 整套默认；段存在 → host/port/user/database 逐项回退，
// password 以写入值为准（未写入视为空密码，不回退默认密码）。
func (c *ServerConfig) ResolvedMySQL() MySQLConfig {
	cfg := MySQLConfig{
		Host:     defaultMySQLHost,
		Port:     defaultMySQLPort,
		User:     defaultMySQLUser,
		Password: defaultMySQLPassword,
		Database: defaultMySQLDatabase,
	}
	if c.MySQL == nil {
		return cfg
	}
	if c.MySQL.Host != "" {
		cfg.Host = c.MySQL.Host
	}
	if c.MySQL.Port != 0 {
		cfg.Port = c.MySQL.Port
	}
	if c.MySQL.User != "" {
		cfg.User = c.MySQL.User
	}
	if c.MySQL.Database != "" {
		cfg.Database = c.MySQL.Database
	}
	cfg.Password = c.MySQL.Password
	return cfg
}

// ResolvedRedis 返回补齐默认值后的 Redis 连接参数，回退规则同 ResolvedMySQL。
func (c *ServerConfig) ResolvedRedis() RedisConfig {
	cfg := RedisConfig{
		Addr: defaultRedisAddr,
		DB:   defaultRedisDB,
	}
	if c.Redis == nil {
		return cfg
	}
	if c.Redis.Addr != "" {
		cfg.Addr = c.Redis.Addr
	}
	if c.Redis.DB != 0 {
		cfg.DB = c.Redis.DB
	}
	cfg.Password = c.Redis.Password
	return cfg
}

func LoadConfig() {
	v := viper.New()
	v.SetConfigFile("./config.yaml")

	if err := v.ReadInConfig(); err != nil {
		fmt.Fprintln(os.Stderr, "读取 config.yaml 失败（需与可执行文件同目录，并从该目录启动）:", err)
		os.Exit(1)
	}

	if err := v.Unmarshal(&Config); err != nil {
		os.Exit(1)
	}
}
