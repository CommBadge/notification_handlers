package main

import (
	"context"
	"time"
)

const (
	StatusOnline  = "online"
	StatusOffline = "offline"
)

// StreamStatus is the persisted live/offline state of a Twitch broadcaster,
// stored so other notification handlers (e.g. a future auto-shoutout handler)
// can look up whether a user is currently streaming.
type StreamStatus struct {
	Status           string     `json:"status"`
	BroadcasterID    string     `json:"broadcaster_user_id"`
	BroadcasterLogin string     `json:"broadcaster_user_login,omitempty"`
	BroadcasterName  string     `json:"broadcaster_user_name,omitempty"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// StreamState persists the online/offline state of broadcasters.
type StreamState interface {
	// SetOnline records that the broadcaster is live. It should be idempotent:
	// repeated twitch.online events must not clear the original StartedAt.
	SetOnline(ctx context.Context, event StreamOnlineEvent) error
	// SetOffline records that the broadcaster went offline.
	SetOffline(ctx context.Context, event StreamOfflineEvent) error
	// Get returns the current state, or nil if the broadcaster is unknown.
	Get(ctx context.Context, broadcasterID string) (*StreamStatus, error)
}
