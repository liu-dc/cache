package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	rdb *redis.Client // 替换原错误的 map[string]*interface{}
	ctx context.Context
	// 统计字段
	stats struct {
		hits            int64 // 缓存命中次数
		misses          int64 // 缓存未命中次数
		setCount        int64 // 设置缓存次数
		delCount        int64 // 删除缓存次数
		totalOperations int64 // 总操作次数
	}
	statsMu sync.Mutex // 统计字段的锁
}

func (r *RedisCache) GetStruct(key string, out interface{}) bool {
	// 从Redis读取JSON字符串
	data, err := r.rdb.Get(r.ctx, key).Bytes() // 直接读取字节，避免字符串转换
	if err != nil {
		r.statsMu.Lock()
		r.stats.misses++
		r.stats.totalOperations++
		r.statsMu.Unlock()
		return false
	}

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.hits++
	r.stats.totalOperations++
	r.statsMu.Unlock()

	// 反序列化为结构体
	if err = json.Unmarshal(data, out); err != nil {
		// 生产环境建议加日志：fmt.Printf("结构体反序列化失败：%v", err)
		return false
	}
	return true
}

func (r *RedisCache) SetStruct(key string, value interface{}, expiration time.Duration) error {
	// 序列化结构体为JSON字符串
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("结构体序列化失败：%w", err)
	}
	// 写入Redis
	if err := r.rdb.Set(r.ctx, key, data, expiration).Err(); err != nil {
		return fmt.Errorf("redis写入失败：%w", err)
	}

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.setCount++
	r.stats.totalOperations++
	r.statsMu.Unlock()

	return nil
}

func (r *RedisCache) Uninstall() {
	_ = r.rdb.Close()
}

func (r *RedisCache) Get(key string) (interface{}, bool) {
	val, err := r.rdb.Get(r.ctx, key).Result()
	if err != nil {
		// redis.Nil 表示key不存在，其他错误（如网络问题）也视为不存在
		r.statsMu.Lock()
		r.stats.misses++
		r.stats.totalOperations++
		r.statsMu.Unlock()
		return nil, false
	}

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.hits++
	r.stats.totalOperations++
	r.statsMu.Unlock()

	// 尝试转换为bool类型
	if boolVal, err := strconv.ParseBool(val); err == nil {
		return boolVal, true
	}

	// 尝试转换为int类型
	if intVal, err := strconv.Atoi(val); err == nil {
		return intVal, true
	}

	// 尝试转换为float64类型
	if floatVal, err := strconv.ParseFloat(val, 64); err == nil {
		return floatVal, true
	}

	// 所有转换都失败，返回原始字符串
	return val, true
}

func (r *RedisCache) GetString(key string) (string, bool) {
	val, ok := r.Get(key)
	if !ok {
		return "", false
	}
	// 安全断言为string（Redis返回的是string）
	strVal, ok := val.(string)
	return strVal, ok
}

func (r *RedisCache) GetInt(key string) (int, bool) {
	strVal, ok := r.GetString(key)
	if !ok {
		return 0, false
	}
	// 字符串转int，失败则返回0+false
	intVal, err := strconv.Atoi(strVal)
	if err != nil {
		return 0, false
	}
	return intVal, true
}

func (r *RedisCache) GetFloat(key string) (float64, bool) {
	strVal, ok := r.GetString(key)
	if !ok {
		return 0, false
	}
	// 字符串转float64，失败则返回0+false
	floatVal, err := strconv.ParseFloat(strVal, 64)
	if err != nil {
		return 0, false
	}
	return floatVal, true
}

func (r *RedisCache) GetBool(key string) (bool, bool) {
	strVal, ok := r.GetString(key)
	if !ok {
		return false, false
	}
	// 字符串转bool，失败则返回false+false
	boolVal, err := strconv.ParseBool(strVal)
	if err != nil {
		return false, false
	}
	return boolVal, true
}

func (r *RedisCache) Set(key string, value interface{}, expiration time.Duration) {
	// 将任意类型值转为字符串
	var strVal string
	switch v := value.(type) {
	case string:
		strVal = v
	case int:
		strVal = strconv.Itoa(v)
	case int32:
		strVal = strconv.FormatInt(int64(v), 10)
	case int64:
		strVal = strconv.FormatInt(v, 10)
	case uint:
		strVal = strconv.FormatUint(uint64(v), 10)
	case uint32:
		strVal = strconv.FormatUint(uint64(v), 10)
	case uint64:
		strVal = strconv.FormatUint(v, 10)
	case float32:
		strVal = strconv.FormatFloat(float64(v), 'f', -1, 32)
	case float64:
		strVal = strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		strVal = strconv.FormatBool(v)
	case []byte:
		strVal = string(v)
	case error:
		strVal = v.Error()
	default:
		// 复杂类型使用JSON序列化
		if jsonVal, err := json.Marshal(v); err == nil {
			strVal = string(jsonVal)
		} else {
			// 作为最后手段，使用fmt.Sprintf
			strVal = fmt.Sprintf("%v", v)
		}
	}

	// 写入Redis，忽略错误（生产环境可加日志）
	_ = r.rdb.Set(r.ctx, key, strVal, expiration).Err()

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.setCount++
	r.stats.totalOperations++
	r.statsMu.Unlock()
}

func (r *RedisCache) Del(key string) {
	_ = r.rdb.Del(r.ctx, key).Err()

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.delCount++
	r.stats.totalOperations++
	r.statsMu.Unlock()
}

func (r *RedisCache) Exists(key string) bool {
	exists, err := r.rdb.Exists(r.ctx, key).Result()
	if err != nil || exists == 0 {
		return false
	}
	return true
}

func (r *RedisCache) PrefixKey(prefix string) []string {
	var keys []string
	// SCAN遍历：cursor=0开始，匹配prefix*，每次遍历100条
	iter := r.rdb.Scan(r.ctx, 0, prefix+"*", 100).Iterator()
	for iter.Next(r.ctx) {
		keys = append(keys, iter.Val())
	}
	// 忽略遍历错误（生产环境可加日志）
	_ = iter.Err()
	return keys
}

func (r *RedisCache) Expire(key string, expiration time.Duration) {
	// expiration<=0 时，Redis的Expire会返回错误，此处直接忽略
	if expiration > 0 {
		_ = r.rdb.Expire(r.ctx, key, expiration).Err()
	} else if expiration < 0 {
		// 过期时间<0，直接删除key
		r.Del(key)
	}
}

// 批量设置缓存
func (r *RedisCache) SetMulti(values map[string]interface{}, expiration time.Duration) error {
	if len(values) == 0 {
		return nil
	}

	// 使用Redis的Pipeline批量执行
	pipe := r.rdb.Pipeline()

	for key, value := range values {
		// 将任意类型值转为字符串
		var strVal string
		switch v := value.(type) {
		case string:
			strVal = v
		case int:
			strVal = strconv.Itoa(v)
		case int32:
			strVal = strconv.FormatInt(int64(v), 10)
		case int64:
			strVal = strconv.FormatInt(v, 10)
		case uint:
			strVal = strconv.FormatUint(uint64(v), 10)
		case uint32:
			strVal = strconv.FormatUint(uint64(v), 10)
		case uint64:
			strVal = strconv.FormatUint(v, 10)
		case float32:
			strVal = strconv.FormatFloat(float64(v), 'f', -1, 32)
		case float64:
			strVal = strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			strVal = strconv.FormatBool(v)
		case []byte:
			strVal = string(v)
		case error:
			strVal = v.Error()
		default:
			// 复杂类型使用JSON序列化
			if jsonVal, err := json.Marshal(v); err == nil {
				strVal = string(jsonVal)
			} else {
				// 作为最后手段，使用fmt.Sprintf
				strVal = fmt.Sprintf("%v", v)
			}
		}

		pipe.Set(r.ctx, key, strVal, expiration)
	}

	// 执行pipeline中的所有命令
	_, err := pipe.Exec(r.ctx)

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.setCount += int64(len(values))
	r.stats.totalOperations += int64(len(values))
	r.statsMu.Unlock()

	return err
}

// 批量获取缓存
func (r *RedisCache) GetMulti(keys []string) map[string]interface{} {
	if len(keys) == 0 {
		return make(map[string]interface{})
	}

	// 使用Redis的MGET命令批量获取
	values, err := r.rdb.MGet(r.ctx, keys...).Result()
	if err != nil {
		// 全部视为未命中
		r.statsMu.Lock()
		r.stats.misses += int64(len(keys))
		r.stats.totalOperations += int64(len(keys))
		r.statsMu.Unlock()
		return make(map[string]interface{})
	}

	result := make(map[string]interface{})
	var hits, misses int64

	for i, key := range keys {
		if values[i] == nil {
			misses++
			continue
		}

		hits++
		valStr := values[i].(string)

		// 尝试转换为bool类型
		if boolVal, err := strconv.ParseBool(valStr); err == nil {
			result[key] = boolVal
			continue
		}

		// 尝试转换为int类型
		if intVal, err := strconv.Atoi(valStr); err == nil {
			result[key] = intVal
			continue
		}

		// 尝试转换为float64类型
		if floatVal, err := strconv.ParseFloat(valStr, 64); err == nil {
			result[key] = floatVal
			continue
		}

		// 所有转换都失败，返回原始字符串
		result[key] = valStr
	}

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.hits += hits
	r.stats.misses += misses
	r.stats.totalOperations += int64(len(keys))
	r.statsMu.Unlock()

	return result
}

// 批量删除缓存
func (r *RedisCache) DelMulti(keys []string) {
	if len(keys) == 0 {
		return
	}

	// 使用Redis的DEL命令批量删除
	_ = r.rdb.Del(r.ctx, keys...).Err()

	// 更新统计信息
	r.statsMu.Lock()
	r.stats.delCount += int64(len(keys))
	r.stats.totalOperations += int64(len(keys))
	r.statsMu.Unlock()
}

// 获取缓存统计信息
func (r *RedisCache) GetStats() Stats {
	// Redis缓存项数量需要单独查询
	itemCount, _ := r.rdb.DBSize(r.ctx).Result()

	// 获取统计信息
	r.statsMu.Lock()
	defer r.statsMu.Unlock()

	// 计算命中率
	var hitRate float64
	if r.stats.hits+r.stats.misses > 0 {
		hitRate = float64(r.stats.hits) / float64(r.stats.hits+r.stats.misses)
	}

	return Stats{
		Hits:            r.stats.hits,
		Misses:          r.stats.misses,
		SetCount:        r.stats.setCount,
		DelCount:        r.stats.delCount,
		TotalOperations: r.stats.totalOperations,
		ItemCount:       itemCount,
		HitRate:         hitRate,
	}
}

// 重置缓存统计信息
func (r *RedisCache) ResetStats() {
	r.statsMu.Lock()
	defer r.statsMu.Unlock()

	r.stats.hits = 0
	r.stats.misses = 0
	r.stats.setCount = 0
	r.stats.delCount = 0
	r.stats.totalOperations = 0
}
