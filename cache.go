package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

var cache ICache

// Stats 缓存统计信息
type Stats struct {
	Hits            int64   // 缓存命中次数
	Misses          int64   // 缓存未命中次数
	SetCount        int64   // 设置缓存次数
	DelCount        int64   // 删除缓存次数
	TotalOperations int64   // 总操作次数
	ItemCount       int64   // 当前缓存项数量
	HitRate         float64 // 命中率
}

type ICache interface {
	Get(key string) (interface{}, bool)
	GetStruct(key string, out interface{}) bool
	GetString(key string) (string, bool)
	GetInt(key string) (int, bool)
	GetFloat(key string) (float64, bool)
	GetBool(key string) (bool, bool)
	Set(key string, value interface{}, expiration time.Duration)
	SetStruct(key string, value interface{}, expiration time.Duration) error
	Del(key string)
	Exists(key string) bool
	PrefixKey(key string) []string
	Expire(key string, expiration time.Duration)
	Uninstall()
	// 批量操作方法
	SetMulti(values map[string]interface{}, expiration time.Duration) error
	GetMulti(keys []string) map[string]interface{}
	DelMulti(keys []string)
	// 统计方法
	GetStats() Stats
	ResetStats()
}

func NewMemory() ICache {
	cache := &MemoryCache{
		data:     make(map[string]*cacheItem), // 初始化map，避免nil panic
		stopChan: make(chan struct{}),
	}
	// 启动定时清理
	cache.startCleanupTimer()
	return cache
}
func NewRedis(addr string, password string, db int) ICache {
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,     // Redis 服务器地址
		Password: password, // 没有密码则留空
		DB:       db,       // 使用默认数据库
	})
	var ctx = context.Background()
	_, err := rdb.Ping(ctx).Result()
	if err != nil {
		panic(err)
	}
	return &RedisCache{
		rdb: rdb,
		ctx: ctx,
	}
}
