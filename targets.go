package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	TargetKindPersonal  = "personal"
	TargetKindCommunity = "community"
)

// DiscordTarget is a channel that should receive a go-live notification for a
// broadcaster. Kind identifies whether it is the streamer's own configured
// channel (TargetKindPersonal) or a community live channel
// (TargetKindCommunity).
type DiscordTarget struct {
	Kind          string
	ChannelID     string
	CommunityID   string
	CommunityName string
}

// Targets resolves the Discord channels that should be notified when a
// broadcaster goes live.
type Targets interface {
	ResolveOnlineTargets(ctx context.Context, broadcasterUserID string) ([]DiscordTarget, error)
}

// PGTargets resolves targets from the CommBadge database:
//   - the user's own configured notification channel (users.notification_discord_channel_id)
//   - the live channel of every community the user is a member of that has one
//     configured (communities.live_channel_id)
type PGTargets struct {
	pool *pgxpool.Pool
}

func NewPGTargets(pool *pgxpool.Pool) *PGTargets {
	return &PGTargets{pool: pool}
}

func (t *PGTargets) ResolveOnlineTargets(ctx context.Context, broadcasterUserID string) ([]DiscordTarget, error) {
	var targets []DiscordTarget

	var personalChannelID string
	err := t.pool.QueryRow(ctx, `
		SELECT notification_discord_channel_id
		FROM users
		WHERE twitch_id = $1
	`, broadcasterUserID).Scan(&personalChannelID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("look up user by twitch id: %w", err)
	}
	if personalChannelID != "" {
		targets = append(targets, DiscordTarget{
			Kind:      TargetKindPersonal,
			ChannelID: personalChannelID,
		})
	}

	rows, err := t.pool.Query(ctx, `
		SELECT c.id, c.name, c.live_channel_id
		FROM communities c
		JOIN community_members cm ON cm.community_id = c.id
		JOIN users u ON u.id = cm.user_id
		WHERE u.twitch_id = $1 AND c.live_channel_id <> ''
		ORDER BY c.name
	`, broadcasterUserID)
	if err != nil {
		return nil, fmt.Errorf("look up community targets: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var communityID, communityName, liveChannelID string
		if err := rows.Scan(&communityID, &communityName, &liveChannelID); err != nil {
			return nil, fmt.Errorf("scan community target: %w", err)
		}
		targets = append(targets, DiscordTarget{
			Kind:          TargetKindCommunity,
			ChannelID:     liveChannelID,
			CommunityID:   communityID,
			CommunityName: communityName,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate community targets: %w", err)
	}

	return targets, nil
}
