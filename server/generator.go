//go:build ignore

// 代码生成器，与 server/main.go 同包 main，必须加 ignore 标签，
// 否则 `go build ./...` 会报 main 重复定义。
// 运行：go run ./server/generator.go
package main

import (
	"agent-web/server/global"
	"agent-web/server/model"
	"gorm.io/driver/mysql"
	"gorm.io/gen"
	"gorm.io/gorm"
	"log"
	"os"
)

func main() {

	global.LoadConfig()
	dsn := global.BuildMySQLDSN(global.Config.ResolvedMySQL())
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		SkipDefaultTransaction: false,
	})
	if err != nil {
		log.Fatalf("数据库错误:%v", err)
		os.Exit(1)
	}

	g := gen.NewGenerator(gen.Config{
		OutPath: "./server/dao",
		Mode:    gen.WithoutContext | gen.WithDefaultQuery | gen.WithQueryInterface | gen.WithGeneric, // generate mode
	})

	// gormdb, _ := gorm.Open(mysql.Open("root:@(127.0.0.1:3306)/demo?charset=utf8mb4&parseTime=True&loc=Local"))
	g.UseDB(db) // reuse your gorm db

	// Generate basic type-safe DAO API for struct `model.User` following conventions
	g.ApplyBasic(model.Task{})

	// Generate the code
	g.Execute()
}
