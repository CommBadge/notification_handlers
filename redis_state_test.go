package main

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestState(t *testing.T) (*RedisStreamState, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { client.Close() })
	return NewRedisStreamState(client), mr
}

func onlineEvent() StreamOnlineEvent {
	return StreamOnlineEvent{
		ID:                   "evt-1",
		BroadcasterUserID:    "900000000000000002",
		BroadcasterUserLogin: "teststreamer",
		BroadcasterUserName:  "TestStreamer",
		StartedAt:            time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC),
	}
}

func TestRedisStreamState_SetOnlineAndGet(t *testing.T) {
	state, _ := newTestState(t)
	ctx := context.Background()

	if err := state.SetOnline(ctx, onlineEvent()); err != nil {
		t.Fatalf("SetOnline: %v", err)
	}

	got, err := state.Get(ctx, "900000000000000002")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got == nil {
		t.Fatal("expected state, got nil")
	}
	if got.Status != StatusOnline {
		t.Fatalf("expected online, got %q", got.Status)
	}
	if got.BroadcasterLogin != "teststreamer" || got.BroadcasterName != "TestStreamer" {
		t.Fatalf("unexpected state: %+v", got)
	}
	if !got.StartedAt.Equal(onlineEvent().StartedAt) {
		t.Fatalf("expected started_at %v, got %v", onlineEvent().StartedAt, got.StartedAt)
	}
}

func TestRedisStreamState_RepeatedOnlineKeepsStartedAt(t *testing.T) {
	state, mr := newTestState(t)
	ctx := context.Background()

	first := onlineEvent()
	first.StartedAt = time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	if err := state.SetOnline(ctx, first); err != nil {
		t.Fatalf("SetOnline: %v", err)
	}

	// The mock re-delivers stream.online every few seconds with a fresh
	// started_at; the original start must survive.
	second := first
	second.StartedAt = time.Now().UTC()
	if err := state.SetOnline(ctx, second); err != nil {
		t.Fatalf("SetOnline: %v", err)
	}

	got, _ := state.Get(ctx, "900000000000000002")
	if !got.StartedAt.Equal(first.StartedAt) {
		t.Fatalf("expected original started_at %v, got %v", first.StartedAt, got.StartedAt)
	}

	// Repeated online events reset the TTL instead of letting it expire.
	if ttl := mr.TTL(streamStateKey("900000000000000002")); ttl != onlineTTL {
		t.Fatalf("expected TTL %v, got %v", onlineTTL, ttl)
	}
}

func TestRedisStreamState_OnlineAfterOfflineStartsNewSession(t *testing.T) {
	state, _ := newTestState(t)
	ctx := context.Background()

	if err := state.SetOffline(ctx, StreamOfflineEvent{BroadcasterUserID: "900000000000000002"}); err != nil {
		t.Fatalf("SetOffline: %v", err)
	}

	newStart := time.Now().UTC()
	evt := onlineEvent()
	evt.StartedAt = newStart
	if err := state.SetOnline(ctx, evt); err != nil {
		t.Fatalf("SetOnline: %v", err)
	}

	got, _ := state.Get(ctx, "900000000000000002")
	if got.Status != StatusOnline {
		t.Fatalf("expected online, got %q", got.Status)
	}
	if !got.StartedAt.Equal(newStart) {
		t.Fatalf("expected new started_at %v, got %v", newStart, got.StartedAt)
	}
}

func TestRedisStreamState_SetOfflineAndGet(t *testing.T) {
	state, _ := newTestState(t)
	ctx := context.Background()

	if err := state.SetOffline(ctx, StreamOfflineEvent{
		BroadcasterUserID:    "900000000000000002",
		BroadcasterUserLogin: "teststreamer",
		BroadcasterUserName:  "TestStreamer",
	}); err != nil {
		t.Fatalf("SetOffline: %v", err)
	}

	got, err := state.Get(ctx, "900000000000000002")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got == nil || got.Status != StatusOffline {
		t.Fatalf("expected offline state, got %+v", got)
	}
	if got.StartedAt != nil {
		t.Fatalf("offline state should not carry started_at, got %v", got.StartedAt)
	}
}

func TestRedisStreamState_GetUnknown(t *testing.T) {
	state, _ := newTestState(t)

	got, err := state.Get(context.Background(), "nobody")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil for unknown broadcaster, got %+v", got)
	}
}
