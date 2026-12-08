package global

import "github.com/redis/go-redis/v9"

var Rdb *redis.Client

func InitRedis() {
	cfg := Config.ResolvedRedis()
	Rdb = redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
}
