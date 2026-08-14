package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// streamStateKeyPrefix prefixes every stream-state key in redis.
	streamStateKeyPrefix = "commbadge:stream:"

	// onlineTTL bounds how long an "online" marker survives if no offline
	// event is received (e.g. a missed webhook). Repeated twitch.online events
	// reset it, so a long-running stream is never expired while events flow.
	onlineTTL = 24 * time.Hour
	// offlineTTL keeps a definite "offline" answer available to readers for a
	// day; after that the key expires and Get returns nil (not live).
	offlineTTL = 24 * time.Hour
)

// RedisStreamState persists broadcaster stream state in redis, keyed by
// broadcaster_user_id.
type RedisStreamState struct {
	client redis.Cmdable
	now    func() time.Time
}

func NewRedisStreamState(client redis.Cmdable) *RedisStreamState {
	return &RedisStreamState{client: client, now: time.Now}
}

func streamStateKey(broadcasterID string) string {
	return streamStateKeyPrefix + broadcasterID
}

func (s *RedisStreamState) SetOnline(ctx context.Context, event StreamOnlineEvent) error {
	status := &StreamStatus{
		Status:           StatusOnline,
		BroadcasterID:    event.BroadcasterUserID,
		BroadcasterLogin: event.BroadcasterUserLogin,
		BroadcasterName:  event.BroadcasterUserName,
		StartedAt:        &event.StartedAt,
		UpdatedAt:        s.now().UTC(),
	}

	// Keep the original StartedAt of the current stream when we're already
	// online; only a fresh transition to online starts a new session.
	existing, err := s.Get(ctx, event.BroadcasterUserID)
	if err != nil {
		return err
	}
	if existing != nil && existing.Status == StatusOnline {
		status.StartedAt = existing.StartedAt
	}

	return s.save(ctx, status, onlineTTL)
}

func (s *RedisStreamState) SetOffline(ctx context.Context, event StreamOfflineEvent) error {
	status := &StreamStatus{
		Status:           StatusOffline,
		BroadcasterID:    event.BroadcasterUserID,
		BroadcasterLogin: event.BroadcasterUserLogin,
		BroadcasterName:  event.BroadcasterUserName,
		UpdatedAt:        s.now().UTC(),
	}
	return s.save(ctx, status, offlineTTL)
}

func (s *RedisStreamState) Get(ctx context.Context, broadcasterID string) (*StreamStatus, error) {
	raw, err := s.client.Get(ctx, streamStateKey(broadcasterID)).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get stream state: %w", err)
	}

	var status StreamStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		return nil, fmt.Errorf("decode stream state: %w", err)
	}
	return &status, nil
}

func (s *RedisStreamState) save(ctx context.Context, status *StreamStatus, ttl time.Duration) error {
	raw, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("encode stream state: %w", err)
	}
	if err := s.client.Set(ctx, streamStateKey(status.BroadcasterID), raw, ttl).Err(); err != nil {
		return fmt.Errorf("save stream state: %w", err)
	}
	return nil
}
