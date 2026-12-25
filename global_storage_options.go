package redis_locks

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
	redis_storage "github.com/storage-lock/go-redis-storage"
	storage_lock "github.com/storage-lock/go-storage-lock"
	storage_lock_factory "github.com/storage-lock/go-storage-lock-factory"
)

// 本文件补齐 T4 审查发现的透传缺口：redis-locks 此前完全没有「底层 Storage 参数」
// 入口，调用方无法指定 KeyPrefix（影响多业务共用同一 Redis 实例时的隔离）。
//
// 关于时间源：Redis 的 GetTime 走 TIME 命令（服务端时间），RedisStorageOptions
// 没有 TimeProvider 字段，因此这里**有意不提供**时间源注入——这是介质本身的
// 能力决定的，不是封装漏传（见 go-redis-storage/redis_storage_option.go）。
//
// 注意：工厂按 client 指针（或 uri 字符串）单例缓存，第一次初始化后
// storageOptions 不再生效；想换参数请自行管理工厂生命周期。

// GetRedisLockFactoryByClientWithStorageOptions 与 GetRedisLockFactoryByClient 相同，
// 可额外指定底层 RedisStorageOptions。storageOptions 为 nil 时等价于旧入口。
//
// storageOptions 的 ConnectionManager 会被强制替换为「复用入参 client」的连接管理器，
// 其余字段（KeyPrefix）按调用方传入的值生效（空值则保留 RedisStorageOptions 的默认前缀）。
func GetRedisLockFactoryByClientWithStorageOptions(ctx context.Context, client *redis.Client, storageOptions *redis_storage.RedisStorageOptions) (*storage_lock_factory.StorageLockFactory[*redis.Client], error) {
	if storageOptions == nil {
		return GetRedisLockFactoryByClient(ctx, client)
	}
	if client == nil {
		return nil, fmt.Errorf("client can not nil")
	}
	return redisClientStorageLockFactoryBeanFactory.GetOrInit(ctx, client, func(ctx context.Context) (*storage_lock_factory.StorageLockFactory[*redis.Client], error) {
		storageOptions.SetConnectionManager(redis_storage.NewRedisConnectionManagerFromClient(client))
		storage, err := redis_storage.NewRedisStorage(ctx, storageOptions)
		if err != nil {
			return nil, err
		}
		return storage_lock_factory.NewStorageLockFactory[*redis.Client](storage, storageOptions.ConnectionManager), nil
	})
}

// NewRedisLockByClientWithStorageOptions 从已有 Redis 客户端 + 底层 Storage 选项 + 锁选项创建锁。
func NewRedisLockByClientWithStorageOptions(ctx context.Context, client *redis.Client, lockId string, storageOptions *redis_storage.RedisStorageOptions, options *storage_lock.StorageLockOptions) (*storage_lock.StorageLock, error) {
	factory, err := GetRedisLockFactoryByClientWithStorageOptions(ctx, client, storageOptions)
	if err != nil {
		return nil, err
	}
	if options == nil {
		return factory.CreateLock(lockId)
	}
	if options.LockId == "" {
		options.LockId = lockId
	}
	return factory.CreateLockWithOptions(options)
}

// GetRedisLockFactoryByURIWithStorageOptions 与 GetRedisLockFactoryByURI 相同，
// 可额外指定底层 RedisStorageOptions。storageOptions 为 nil 时等价于旧入口。
func GetRedisLockFactoryByURIWithStorageOptions(ctx context.Context, uri string, storageOptions *redis_storage.RedisStorageOptions) (*storage_lock_factory.StorageLockFactory[*redis.Client], error) {
	if storageOptions == nil {
		return GetRedisLockFactoryByURI(ctx, uri)
	}
	return redisURIStorageLockFactoryBeanFactory.GetOrInit(ctx, uri, func(ctx context.Context) (*storage_lock_factory.StorageLockFactory[*redis.Client], error) {
		storageOptions.SetConnectionManager(redis_storage.NewRedisConnectionManagerFromURI(uri))
		storage, err := redis_storage.NewRedisStorage(ctx, storageOptions)
		if err != nil {
			return nil, err
		}
		return storage_lock_factory.NewStorageLockFactory[*redis.Client](storage, storageOptions.ConnectionManager), nil
	})
}

// NewRedisLockByURIWithStorageOptions 从 URI + 底层 Storage 选项 + 锁选项创建锁。
func NewRedisLockByURIWithStorageOptions(ctx context.Context, uri string, lockId string, storageOptions *redis_storage.RedisStorageOptions, options *storage_lock.StorageLockOptions) (*storage_lock.StorageLock, error) {
	factory, err := GetRedisLockFactoryByURIWithStorageOptions(ctx, uri, storageOptions)
	if err != nil {
		return nil, err
	}
	if options == nil {
		return factory.CreateLock(lockId)
	}
	if options.LockId == "" {
		options.LockId = lockId
	}
	return factory.CreateLockWithOptions(options)
}
