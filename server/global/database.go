package global

import (
	"agent-web/server/model"
	"log"
	"os"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var Database *gorm.DB

func InitDatabase() {
	dsn := "root:123456@tcp(127.0.0.1:3306)/agent?charset=utf8mb4&parseTime=True&loc=Local"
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
