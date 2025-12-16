package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// 测试MemoryCache的GetStruct方法
func TestMemoryCache_GetStruct(t *testing.T) {
	// 创建测试结构体
	type User struct {
		Name  string
		Age   int
		Email string
	}

	// 初始化内存缓存
	cache := NewMemory()
	defer cache.Uninstall()

	// 测试直接存储结构体
	user1 := User{Name: "张三", Age: 30, Email: "zhangsan@example.com"}
	cache.Set("user:1", user1, time.Hour)

	// 测试从缓存获取结构体
	var result User
	if !cache.GetStruct("user:1", &result) {
		t.Error("GetStruct failed for direct struct")
	}

	if result.Name != user1.Name || result.Age != user1.Age || result.Email != user1.Email {
		t.Errorf("GetStruct returned wrong data: expected %+v, got %+v", user1, result)
	}

	// 测试存储map[string]interface{}
	userMap := map[string]interface{}{
		"Name":  "李四",
		"Age":   25,
		"Email": "lisi@example.com",
	}
	cache.Set("user:2", userMap, time.Hour)

	// 测试从map获取结构体
	var result2 User
	if !cache.GetStruct("user:2", &result2) {
		t.Error("GetStruct failed for map[string]interface{}")
	}

	if result2.Name != userMap["Name"].(string) || result2.Age != userMap["Age"].(int) || result2.Email != userMap["Email"].(string) {
		t.Errorf("GetStruct returned wrong data from map: expected %+v, got %+v", userMap, result2)
	}

	// 测试不存在的key
	var result3 User
	if cache.GetStruct("user:3", &result3) {
		t.Error("GetStruct should return false for non-existent key")
	}
}

// 测试MemoryCache的并发安全
func TestMemoryCache_ConcurrentSafety(t *testing.T) {
	cache := NewMemory()
	defer cache.Uninstall()

	var wg sync.WaitGroup
	const concurrentCount = 1000
	const keyCount = 100

	// 并发写入测试
	wg.Add(concurrentCount)
	for i := 0; i < concurrentCount; i++ {
		go func(index int) {
			defer wg.Done()
			key := fmt.Sprintf("key:%d", index%keyCount)
			value := fmt.Sprintf("value:%d", index)
			cache.Set(key, value, time.Hour)
		}(i)
	}
	wg.Wait()

	// 并发读取测试
	wg.Add(concurrentCount)
	for i := 0; i < concurrentCount; i++ {
		go func(index int) {
			defer wg.Done()
			key := fmt.Sprintf("key:%d", index%keyCount)
			cache.Get(key)
		}(i)
	}
	wg.Wait()

	// 并发读写混合测试
	wg.Add(concurrentCount * 2)
	for i := 0; i < concurrentCount; i++ {
		go func(index int) {
			defer wg.Done()
			key := fmt.Sprintf("mixed:%d", index%keyCount)
			value := fmt.Sprintf("mixed:%d", index)
			cache.Set(key, value, time.Hour)
		}(i)

		go func(index int) {
			defer wg.Done()
			key := fmt.Sprintf("mixed:%d", index%keyCount)
			cache.Get(key)
		}(i)
	}
	wg.Wait()

	t.Log("Concurrent safety test passed")
}

// 测试MemoryCache的过期机制
func TestMemoryCache_Expiration(t *testing.T) {
	cache := NewMemory()
	defer cache.Uninstall()

	// 测试过期时间
	cache.Set("expire:1", "value1", 100*time.Millisecond)
	cache.Set("expire:2", "value2", 0) // 永不过期

	// 立即检查，应该都存在
	if _, ok := cache.Get("expire:1"); !ok {
		t.Error("expire:1 should exist immediately after set")
	}

	if _, ok := cache.Get("expire:2"); !ok {
		t.Error("expire:2 should exist immediately after set")
	}

	// 等待过期
	time.Sleep(200 * time.Millisecond)

	// 检查过期的key
	if _, ok := cache.Get("expire:1"); ok {
		t.Error("expire:1 should be expired")
	}

	// 检查永不过期的key
	if _, ok := cache.Get("expire:2"); !ok {
		t.Error("expire:2 should not be expired")
	}

	// 测试Exists方法
	if cache.Exists("expire:1") {
		t.Error("Exists should return false for expired key")
	}

	if !cache.Exists("expire:2") {
		t.Error("Exists should return true for non-expired key")
	}
}

// 测试MemoryCache的基本方法
func TestMemoryCache_BasicMethods(t *testing.T) {
	cache := NewMemory()
	defer cache.Uninstall()

	// 测试Set和Get
	cache.Set("key1", "value1", time.Hour)
	if val, ok := cache.Get("key1"); !ok || val != "value1" {
		t.Error("Set/Get failed for string")
	}

	// 测试GetString
	if val, ok := cache.GetString("key1"); !ok || val != "value1" {
		t.Error("GetString failed")
	}

	// 测试GetInt
	cache.Set("key2", 42, time.Hour)
	if val, ok := cache.GetInt("key2"); !ok || val != 42 {
		t.Error("GetInt failed")
	}

	// 测试GetFloat
	cache.Set("key3", 3.14, time.Hour)
	if val, ok := cache.GetFloat("key3"); !ok || val != 3.14 {
		t.Error("GetFloat failed")
	}

	// 测试GetBool
	cache.Set("key4", true, time.Hour)
	if val, ok := cache.GetBool("key4"); !ok || val != true {
		t.Error("GetBool failed")
	}

	// 测试Del
	cache.Del("key1")
	if _, ok := cache.Get("key1"); ok {
		t.Error("Del failed")
	}

	// 测试PrefixKey
	cache.Set("user:1", "user1", time.Hour)
	cache.Set("user:2", "user2", time.Hour)
	cache.Set("admin:1", "admin1", time.Hour)

	userKeys := cache.PrefixKey("user:")
	if len(userKeys) != 2 {
		t.Errorf("PrefixKey failed: expected 2 user keys, got %d", len(userKeys))
	}

	// 测试Expire
	cache.Set("key5", "value5", time.Hour)
	cache.Expire("key5", 100*time.Millisecond)
	time.Sleep(200 * time.Millisecond)
	if _, ok := cache.Get("key5"); ok {
		t.Error("Expire failed")
	}
}

// 测试SetStruct方法
func TestMemoryCache_SetStruct(t *testing.T) {
	type User struct {
		Name string
		Age  int
	}

	cache := NewMemory()
	defer cache.Uninstall()

	user := User{Name: "王五", Age: 35}
	err := cache.SetStruct("user:3", user, time.Hour)
	if err != nil {
		t.Errorf("SetStruct failed: %v", err)
	}

	var result User
	if !cache.GetStruct("user:3", &result) {
		t.Error("GetStruct failed after SetStruct")
	}

	if result.Name != user.Name || result.Age != user.Age {
		t.Errorf("SetStruct/GetStruct returned wrong data: expected %+v, got %+v", user, result)
	}
}
