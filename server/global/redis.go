package global

import "github.com/redis/go-redis/v9"

var Rdb *redis.Client

func InitRedis() {
	rdb := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
		DB:   1, // use default DB
	})
	Rdb = rdb

}
