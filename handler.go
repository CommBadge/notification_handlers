package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// Handler processes Twitch EventSub notifications arriving via RabbitMQ and
// dispatches Discord messages to the relevant targets. It also maintains the
// broadcaster's stream state for other notification handlers.
type Handler struct {
	Targets Targets
	Poster  Poster
	State   StreamState
	Log     *slog.Logger
}

// HandleOnline dispatches go-live notifications for a stream.online event to
// the streamer's own configured Discord channel and to the live channels of
// every community they belong to. It returns a joined error if any individual
// post fails; other targets are still attempted.
func (h *Handler) HandleOnline(ctx context.Context, event StreamOnlineEvent) error {
	if h.State != nil {
		if err := h.State.SetOnline(ctx, event); err != nil {
			return fmt.Errorf("record online state: %w", err)
		}
		h.Log.Info("recorded stream state", "broadcaster_id", event.BroadcasterUserID, "status", StatusOnline)
	}

	targets, err := h.Targets.ResolveOnlineTargets(ctx, event.BroadcasterUserID)
	if err != nil {
		return fmt.Errorf("resolve targets: %w", err)
	}
	if len(targets) == 0 {
		h.Log.Info("no discord targets for broadcaster", "broadcaster_id", event.BroadcasterUserID)
		return nil
	}

	var postErrs []error
	for _, target := range targets {
		if err := h.Poster.PostMessage(ctx, target.ChannelID, RenderOnlineMessage(event, target)); err != nil {
			postErrs = append(postErrs, fmt.Errorf("post to %s channel %s: %w", target.Kind, target.ChannelID, err))
			continue
		}
		h.Log.Info("posted go-live notification",
			"broadcaster_id", event.BroadcasterUserID,
			"kind", target.Kind,
			"channel_id", target.ChannelID,
			"community", target.CommunityName,
		)
	}

	return errors.Join(postErrs...)
}

// HandleOffline records that the broadcaster went offline. There is no
// Discord message for stream.offline.
func (h *Handler) HandleOffline(ctx context.Context, event StreamOfflineEvent) error {
	if h.State != nil {
		if err := h.State.SetOffline(ctx, event); err != nil {
			return fmt.Errorf("record offline state: %w", err)
		}
		h.Log.Info("recorded stream state", "broadcaster_id", event.BroadcasterUserID, "status", StatusOffline)
	}
	return nil
}

// RenderOnlineMessage renders the Discord message for a stream.online event.
func RenderOnlineMessage(e StreamOnlineEvent, t DiscordTarget) string {
	url := fmt.Sprintf("https://www.twitch.tv/%s", e.BroadcasterUserLogin)
	if t.Kind == TargetKindPersonal {
		return fmt.Sprintf("%s is now live on Twitch — come watch: %s", e.BroadcasterUserName, url)
	}
	return fmt.Sprintf("%s is now live on Twitch! Watch now: %s", e.BroadcasterUserName, url)
}
