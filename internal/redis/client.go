package redis

import (
	"context"
	"log"

	rdb "github.com/redis/go-redis/v9"
)

var Client *rdb.Client

func Init(addr string) {
	Client = rdb.NewClient(&rdb.Options{
		Addr: addr,
	})

	if err := Client.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}
}
