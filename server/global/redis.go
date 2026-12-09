package global

import (
	"context"
	"github.com/redis/go-redis/v9"
	"log"
	"os"
)

var Rdb *redis.Client

func InitRedis() {
	cfg := Config.ResolvedRedis()
	Rdb = redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Username: cfg.Username,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	ping := Rdb.Ping(context.Background())
	if ping.Err() != nil {
		log.Fatalf("connect redis failed:%v", ping.Err())
		os.Exit(1)
	}
}
