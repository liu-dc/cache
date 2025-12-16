package cache

import (
	"reflect"
	"sync"
	"time"
)

type cacheItem struct {
	value      interface{} // 缓存值
	expiration time.Time   // 过期时间点（零值表示永不过期）
}
type MemoryCache struct {
	data     map[string]*cacheItem // 替换原错误的 map[string]*interface{}
	mu       sync.RWMutex          // 并发安全锁
	stopChan chan struct{}         // 用于停止定时清理的通道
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

func (m *MemoryCache) GetStruct(key string, out interface{}) bool {
	val, ok := m.Get(key)
	if !ok {
		return false
	}

	// 确保out是指针类型
	outValue := reflect.ValueOf(out)
	if outValue.Kind() != reflect.Ptr || outValue.IsNil() {
		return false
	}

	// 获取指针指向的类型
	targetType := outValue.Type().Elem()
	sourceValue := reflect.ValueOf(val)

	// 检查类型是否匹配或可以转换
	if sourceValue.Type() == targetType {
		// 类型完全匹配，直接赋值
		outValue.Elem().Set(sourceValue)
		return true
	} else if sourceValue.Type().ConvertibleTo(targetType) {
		// 类型不匹配但可以转换，进行转换后赋值
		outValue.Elem().Set(sourceValue.Convert(targetType))
		return true
	}

	// 尝试将复杂类型转换为结构体
	sourceMap, ok := val.(map[string]interface{})
	if !ok {
		return false
	}

	// 遍历目标结构体的字段，从sourceMap中获取对应的值
	targetElem := outValue.Elem()
	for i := 0; i < targetElem.NumField(); i++ {
		field := targetElem.Field(i)
		fieldType := targetElem.Type().Field(i)
		fieldName := fieldType.Name

		// 检查map中是否有对应的键
		if mapVal, exists := sourceMap[fieldName]; exists {
			// 尝试将map中的值转换为字段类型
			mapValValue := reflect.ValueOf(mapVal)
			if mapValValue.Type().ConvertibleTo(field.Type()) {
				field.Set(mapValValue.Convert(field.Type()))
			}
		}
	}

	return true
}

func (m *MemoryCache) SetStruct(key string, value interface{}, expiration time.Duration) error {
	m.Set(key, value, expiration)
	return nil
}

func (m *MemoryCache) startCleanupTimer() {
	// 每5分钟执行一次清理
	ticker := time.NewTicker(5 * time.Minute)
	go func() {
		for {
			select {
			case <-ticker.C:
				m.cleanExpired()
			case <-m.stopChan:
				ticker.Stop()
				return
			}
		}
	}()
}

func (m *MemoryCache) Uninstall() {
	// 停止定时清理
	close(m.stopChan)
}

func (m *MemoryCache) cleanExpired() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for key, item := range m.data {
		if !item.expiration.IsZero() && now.After(item.expiration) {
			delete(m.data, key)
		}
	}
}
func (m *MemoryCache) Exists(key string) bool {
	_, ok := m.Get(key)
	return ok
}
func (m *MemoryCache) Get(key string) (interface{}, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	v, ok := m.data[key]
	if !ok {
		// 更新统计信息
		m.statsMu.Lock()
		m.stats.misses++
		m.stats.totalOperations++
		m.statsMu.Unlock()
		return nil, false
	}

	if !v.expiration.IsZero() && time.Now().After(v.expiration) {
		// 更新统计信息
		m.statsMu.Lock()
		m.stats.misses++
		m.stats.totalOperations++
		m.statsMu.Unlock()
		return nil, false
	}

	// 更新统计信息
	m.statsMu.Lock()
	m.stats.hits++
	m.stats.totalOperations++
	m.statsMu.Unlock()

	return v.value, ok
}

func (m *MemoryCache) GetString(key string) (string, bool) {
	v, ok := m.Get(key)
	return v.(string), ok
}

func (m *MemoryCache) GetInt(key string) (int, bool) {
	v, ok := m.Get(key)
	return v.(int), ok
}

func (m *MemoryCache) GetFloat(key string) (float64, bool) {
	v, ok := m.Get(key)
	return v.(float64), ok
}

func (m *MemoryCache) GetBool(key string) (bool, bool) {
	v, ok := m.Get(key)
	return v.(bool), ok
}

func (m *MemoryCache) Set(key string, value interface{}, expiration time.Duration) {
	// 计算过期时间点
	var expireTime time.Time
	if expiration > 0 {
		expireTime = time.Now().Add(expiration)
	}

	// 获取写锁，确保并发安全
	m.mu.Lock()
	defer m.mu.Unlock()

	// 写入/覆盖缓存项
	m.data[key] = &cacheItem{
		value:      value,
		expiration: expireTime,
	}

	// 更新统计信息
	m.statsMu.Lock()
	m.stats.setCount++
	m.stats.totalOperations++
	m.statsMu.Unlock()
}

func (m *MemoryCache) Del(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)

	// 更新统计信息
	m.statsMu.Lock()
	m.stats.delCount++
	m.stats.totalOperations++
	m.statsMu.Unlock()
}

func (m *MemoryCache) PrefixKey(prefix string) []string {
	// 读锁遍历查询
	m.mu.RLock()
	defer m.mu.RUnlock()
	var keys []string
	for key := range m.data {
		// 匹配前缀
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			keys = append(keys, key)
		}
	}
	return keys
}

func (m *MemoryCache) Expire(key string, expiration time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.data[key]
	if !ok {
		return // key不存在，直接返回
	}

	if expiration > 0 {
		// 设置新的过期时间
		item.expiration = time.Now().Add(expiration)
	} else if expiration < 0 {
		// 过期时间<0：立即删除
		delete(m.data, key)
	} else {
		// expiration=0：清空过期时间（永不过期）
		item.expiration = time.Time{}
	}
}

// 批量设置缓存
func (m *MemoryCache) SetMulti(values map[string]interface{}, expiration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var expireTime time.Time
	if expiration > 0 {
		expireTime = time.Now().Add(expiration)
	}

	for key, value := range values {
		m.data[key] = &cacheItem{
			value:      value,
			expiration: expireTime,
		}
	}

	// 更新统计信息
	m.statsMu.Lock()
	m.stats.setCount += int64(len(values))
	m.stats.totalOperations += int64(len(values))
	m.statsMu.Unlock()

	return nil
}

// 批量获取缓存
func (m *MemoryCache) GetMulti(keys []string) map[string]interface{} {
	result := make(map[string]interface{})
	now := time.Now()
	var hits, misses int64

	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, key := range keys {
		if item, ok := m.data[key]; ok {
			// 检查是否过期
			if !item.expiration.IsZero() && now.After(item.expiration) {
				misses++
				continue
			}
			result[key] = item.value
			hits++
		} else {
			misses++
		}
	}

	// 更新统计信息
	m.statsMu.Lock()
	m.stats.hits += hits
	m.stats.misses += misses
	m.stats.totalOperations += int64(len(keys))
	m.statsMu.Unlock()

	return result
}

// 批量删除缓存
func (m *MemoryCache) DelMulti(keys []string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, key := range keys {
		delete(m.data, key)
	}

	// 更新统计信息
	m.statsMu.Lock()
	m.stats.delCount += int64(len(keys))
	m.stats.totalOperations += int64(len(keys))
	m.statsMu.Unlock()
}

// 获取缓存统计信息
func (m *MemoryCache) GetStats() Stats {
	// 计算当前缓存项数量
	m.mu.RLock()
	itemCount := int64(len(m.data))
	m.mu.RUnlock()

	// 获取统计信息
	m.statsMu.Lock()
	defer m.statsMu.Unlock()

	// 计算命中率
	var hitRate float64
	if m.stats.hits+m.stats.misses > 0 {
		hitRate = float64(m.stats.hits) / float64(m.stats.hits+m.stats.misses)
	}

	return Stats{
		Hits:            m.stats.hits,
		Misses:          m.stats.misses,
		SetCount:        m.stats.setCount,
		DelCount:        m.stats.delCount,
		TotalOperations: m.stats.totalOperations,
		ItemCount:       itemCount,
		HitRate:         hitRate,
	}
}

// 重置缓存统计信息
func (m *MemoryCache) ResetStats() {
	m.statsMu.Lock()
	defer m.statsMu.Unlock()

	m.stats.hits = 0
	m.stats.misses = 0
	m.stats.setCount = 0
	m.stats.delCount = 0
	m.stats.totalOperations = 0
}
