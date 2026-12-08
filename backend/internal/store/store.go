package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Store struct {
	PG      *pgxpool.Pool
	RDB     *redis.Client
	HotDays int // Redis 热数据保留天数（PostgreSQL 不删数据）
}

func New(ctx context.Context, pgURL, redisAddr, redisPass string, redisDB, hotDays int) (*Store, error) {
	pool, err := pgxpool.New(ctx, pgURL)
	if err != nil {
		return nil, fmt.Errorf("连接 PostgreSQL 失败: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("PostgreSQL 不可用: %w", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPass,
		DB:       redisDB,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("Redis 不可用: %w", err)
	}

	if hotDays <= 0 {
		hotDays = 7
	}
	return &Store{PG: pool, RDB: rdb, HotDays: hotDays}, nil
}

func (s *Store) Close() {
	if s.PG != nil {
		s.PG.Close()
	}
	if s.RDB != nil {
		_ = s.RDB.Close()
	}
}

func (s *Store) HotCutoff() time.Time {
	return time.Now().AddDate(0, 0, -s.HotDays)
}

func keyReports(device string) string { return "mc:rep:" + device }
func keyLatest(device string) string  { return "mc:latest:" + device }
func keySeen(device string) string    { return "mc:seen:" + device }

const keyDevices = "mc:devices"

// MarkSeen 记录设备心跳，TTL 到期即视为离线。
func (s *Store) MarkSeen(ctx context.Context, device string) error {
	return s.RDB.Set(ctx, keySeen(device), time.Now().UnixMilli(), seenTTL).Err()
}
