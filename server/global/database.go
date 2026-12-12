package global

import (
	"agent-web/server/dao"
	"agent-web/server/model"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/glebarez/sqlite"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var Database *gorm.DB

// BuildMySQLDSN 由解析后的配置生成 DSN。
// 功能性参数（charset=utf8mb4、parseTime=True、loc=Local）固定不可配；
// 用驱动 FormatDSN 而非手拼，保证特殊字符密码正确转义。
func BuildMySQLDSN(cfg MySQLConfig) string {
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
	var err error
	var db *gorm.DB
	if Config.Database == "mysql" {
		dsn := BuildMySQLDSN(Config.ResolvedMySQL())
		db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
			SkipDefaultTransaction: false,
		})
	} else if Config.Database == "sqlite" {
		db, err = gorm.Open(sqlite.Open(filepath.Join(DataAbsoluteDir, Config.Sqlite)), &gorm.Config{
			SkipDefaultTransaction: false,
		})
	} else {
		log.Fatalf("暂不支持数据库类别:%v", err)
		os.Exit(1)
	}

	if err != nil {
		log.Fatalf("连接数据库失败:%v", err)
		os.Exit(1)
	}
	Database = db
	// 注意：不要在这里 import dao 并调用 dao.SetDefault。
	// generator.go 依赖本包，而 dao 由 generator 生成，
	// 在此引用 dao 会让生成器自身编译失败（先有鸡还是先有蛋）。
	// dao.SetDefault 已移到 main.go，在 InitDatabase 之后调用。
	err = Database.AutoMigrate(&model.Task{})
	if err != nil {
		log.Fatalf("自动建表失败:%v", err)
		os.Exit(1)
	}
	dao.SetDefault(Database)

}
