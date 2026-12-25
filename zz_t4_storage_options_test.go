package redis_locks

// T4 回归测试：新增的 *WithStorageOptions 入口必须真正把 KeyPrefix 透传到底层
// RedisStorageOptions，而不是只做「等价于旧入口」的空壳。
//
// Redis 无 TimeProvider 字段（GetTime 走服务端 TIME），本包有意不提供时间源注入，
// 所以这里只验证 KeyPrefix 透传与 nil 入参拒绝。

import (
	"context"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"
	redis_storage "github.com/storage-lock/go-redis-storage"
	storage_lock "github.com/storage-lock/go-storage-lock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func t4RedisClient(t *testing.T) *redis.Client {
	t.Helper()
	uri := os.Getenv("STORAGE_LOCK_REDIS_URI")
	if uri == "" {
		t.Skip("STORAGE_LOCK_REDIS_URI not set and redis-server not available")
	}
	opts, err := redis.ParseURL(uri)
	require.NoError(t, err)
	client := redis.NewClient(opts)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestT4_StorageOptions_NilClientRejected(t *testing.T) {
	ctx := context.Background()
	_, err := GetRedisLockFactoryByClientWithStorageOptions(ctx, nil, redis_storage.NewRedisStorageOptions())
	assert.Error(t, err)
}

func TestT4_StorageOptions_KeyPrefixPassthrough(t *testing.T) {
	ctx := context.Background()
	client := t4RedisClient(t)

	prefix := "t4-prefix-" + t.Name()

	factory, err := GetRedisLockFactoryByClientWithStorageOptions(ctx, client, redis_storage.NewRedisStorageOptions().SetKeyPrefix(prefix))
	require.NoError(t, err)
	require.NotNil(t, factory)
	require.NotNil(t, factory.Storage)

	// KeyPrefix 确实落到了底层 Storage：锁只能通过该前缀的 key 被别的实例看到。
	// 直接用同前缀的新 Storage 读回这把锁的 JSON，证明前缀一致。
	other, err := redis_storage.NewRedisStorage(ctx, redis_storage.NewRedisStorageOptions().
		SetConnectionManager(redis_storage.NewRedisConnectionManagerFromClient(client)).
		SetKeyPrefix(prefix))
	require.NoError(t, err)

	options := storage_lock.NewStorageLockOptionsWithLockId("t4-prefix-lock")
	lock, err := factory.CreateLockWithOptions(options)
	require.NoError(t, err)
	require.NoError(t, lock.Lock(ctx, "t4-owner"))

	jsonString, err := other.Get(ctx, "t4-prefix-lock")
	require.NoError(t, err, "同 KeyPrefix 的 Storage 必须能读到锁记录，证明 KeyPrefix 已透传")
	assert.NotEmpty(t, jsonString)

	require.NoError(t, lock.UnLock(ctx, "t4-owner"))
}
