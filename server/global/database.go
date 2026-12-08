package global

import (
	"agent-web/server/model"
	"fmt"
	"log"
	"os"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var Database *gorm.DB

// buildMySQLDSN 由解析后的配置生成 DSN。
// 功能性参数（charset=utf8mb4、parseTime=True、loc=Local）固定不可配；
// 用驱动 FormatDSN 而非手拼，保证特殊字符密码正确转义。
func buildMySQLDSN(cfg MySQLConfig) string {
	dsnCfg := mysqldriver.NewConfig()
	dsnCfg.User = cfg.User
	dsnCfg.Passwd = cfg.Password
	dsnCfg.Net = "tcp"
	dsnCfg.Addr = fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	dsnCfg.DBName = cfg.Database
	dsnCfg.ParseTime = true
	dsnCfg.Loc = time.Local
	dsnCfg.Params = map[string]string{"charset": "utf8mb4"}
	return dsnCfg.FormatDSN()
}

func InitDatabase() {
	dsn := buildMySQLDSN(Config.ResolvedMySQL())
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		SkipDefaultTransaction: false,
	})

	if err != nil {
		log.Fatalf("数据库错误:%v", err)
		os.Exit(1)
	}
	Database = db
	err = Database.AutoMigrate(&model.Task{})
	if err != nil {
		log.Fatalf("自动建表失败:%v", err)
		os.Exit(1)
	}
}
