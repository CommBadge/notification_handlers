package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type fakeTargets struct {
	targets []DiscordTarget
	err     error
}

func (f *fakeTargets) ResolveOnlineTargets(ctx context.Context, broadcasterUserID string) ([]DiscordTarget, error) {
	return f.targets, f.err
}

type fakePoster struct {
	mu    sync.Mutex
	posts []post
	err   error
}

type post struct {
	channelID string
	content   string
}

func (f *fakePoster) PostMessage(ctx context.Context, channelID, content string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.posts = append(f.posts, post{channelID: channelID, content: content})
	return nil
}

func (f *fakePoster) all() []post {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]post, len(f.posts))
	copy(out, f.posts)
	return out
}

type fakeState struct {
	mu   sync.Mutex
	last StreamStatus
	sets int
	err  error
}

func (f *fakeState) SetOnline(ctx context.Context, event StreamOnlineEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sets++
	f.last = StreamStatus{Status: StatusOnline, BroadcasterID: event.BroadcasterUserID}
	return nil
}

func (f *fakeState) SetOffline(ctx context.Context, event StreamOfflineEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sets++
	f.last = StreamStatus{Status: StatusOffline, BroadcasterID: event.BroadcasterUserID}
	return nil
}

func (f *fakeState) Get(ctx context.Context, broadcasterID string) (*StreamStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &f.last, f.err
}

func (f *fakeState) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sets
}

func testEvent() StreamOnlineEvent {
	return StreamOnlineEvent{
		ID:                   "evt-1",
		BroadcasterUserID:    "900000000000000002",
		BroadcasterUserLogin: "teststreamer",
		BroadcasterUserName:  "TestStreamer",
		Type:                 "live",
		StartedAt:            time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC),
	}
}

func TestHandleOnline_PostsPersonalAndCommunity(t *testing.T) {
	targets := &fakeTargets{targets: []DiscordTarget{
		{Kind: TargetKindPersonal, ChannelID: "300000000000000003"},
		{Kind: TargetKindCommunity, ChannelID: "300000000000000006", CommunityID: "com-1", CommunityName: "Testers"},
	}}
	poster := &fakePoster{}
	h := &Handler{Targets: targets, Poster: poster, State: &fakeState{}, Log: testLogger()}

	if err := h.HandleOnline(context.Background(), testEvent()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	posts := poster.all()
	if len(posts) != 2 {
		t.Fatalf("expected 2 posts, got %d: %+v", len(posts), posts)
	}
	if posts[0].channelID != "300000000000000003" {
		t.Fatalf("expected personal channel first, got %+v", posts[0])
	}
	if !strings.Contains(posts[0].content, "TestStreamer is now live") {
		t.Fatalf("unexpected personal content: %q", posts[0].content)
	}
	if !strings.Contains(posts[0].content, "https://www.twitch.tv/teststreamer") {
		t.Fatalf("expected stream url in content: %q", posts[0].content)
	}
	if posts[1].channelID != "300000000000000006" {
		t.Fatalf("expected community channel second, got %+v", posts[1])
	}
	if !strings.Contains(posts[1].content, "Watch now") {
		t.Fatalf("unexpected community content: %q", posts[1].content)
	}
}

func TestHandleOnline_NoTargets_NoPosts(t *testing.T) {
	targets := &fakeTargets{targets: nil}
	poster := &fakePoster{}
	h := &Handler{Targets: targets, Poster: poster, State: &fakeState{}, Log: testLogger()}

	if err := h.HandleOnline(context.Background(), testEvent()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(poster.all()) != 0 {
		t.Fatalf("expected no posts, got %+v", poster.all())
	}
}

func TestHandleOnline_TargetResolutionError(t *testing.T) {
	targets := &fakeTargets{err: errors.New("db down")}
	poster := &fakePoster{}
	h := &Handler{Targets: targets, Poster: poster, State: &fakeState{}, Log: testLogger()}

	if err := h.HandleOnline(context.Background(), testEvent()); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestHandleOnline_PostFailureContinuesAndJoinsErrors(t *testing.T) {
	targets := &fakeTargets{targets: []DiscordTarget{
		{Kind: TargetKindPersonal, ChannelID: "personal-1"},
		{Kind: TargetKindCommunity, ChannelID: "community-1", CommunityName: "Testers"},
	}}
	poster := &fakePoster{err: errors.New("discord 500")}
	h := &Handler{Targets: targets, Poster: poster, State: &fakeState{}, Log: testLogger()}

	err := h.HandleOnline(context.Background(), testEvent())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "personal-1") || !strings.Contains(err.Error(), "community-1") {
		t.Fatalf("expected both target errors in joined error, got %v", err)
	}
}

func TestRenderOnlineMessage_Personal(t *testing.T) {
	got := RenderOnlineMessage(testEvent(), DiscordTarget{Kind: TargetKindPersonal})
	if got != "TestStreamer is now live on Twitch — come watch: https://www.twitch.tv/teststreamer" {
		t.Fatalf("unexpected personal message: %q", got)
	}
}

func TestRenderOnlineMessage_Community(t *testing.T) {
	got := RenderOnlineMessage(testEvent(), DiscordTarget{Kind: TargetKindCommunity})
	if got != "TestStreamer is now live on Twitch! Watch now: https://www.twitch.tv/teststreamer" {
		t.Fatalf("unexpected community message: %q", got)
	}
}

func TestHandleOnline_RecordsOnlineState(t *testing.T) {
	state := &fakeState{}
	h := &Handler{
		Targets: &fakeTargets{targets: []DiscordTarget{{Kind: TargetKindPersonal, ChannelID: "c1"}}},
		Poster:  &fakePoster{},
		State:   state,
		Log:     testLogger(),
	}

	if err := h.HandleOnline(context.Background(), testEvent()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state.count() != 1 || state.last.Status != StatusOnline || state.last.BroadcasterID != "900000000000000002" {
		t.Fatalf("expected online state recorded, got %+v (sets=%d)", state.last, state.count())
	}
}

func TestHandleOnline_StateErrorPreventsPosts(t *testing.T) {
	state := &fakeState{err: errors.New("redis down")}
	poster := &fakePoster{}
	h := &Handler{Targets: &fakeTargets{}, Poster: poster, State: state, Log: testLogger()}

	if err := h.HandleOnline(context.Background(), testEvent()); err == nil {
		t.Fatal("expected error, got nil")
	}
	if len(poster.all()) != 0 {
		t.Fatalf("expected no posts when state recording fails, got %+v", poster.all())
	}
}

func TestHandleOffline_RecordsOfflineState(t *testing.T) {
	state := &fakeState{}
	h := &Handler{Targets: &fakeTargets{}, Poster: &fakePoster{}, State: state, Log: testLogger()}

	event := StreamOfflineEvent{
		BroadcasterUserID:    "900000000000000002",
		BroadcasterUserLogin: "teststreamer",
		BroadcasterUserName:  "TestStreamer",
	}
	if err := h.HandleOffline(context.Background(), event); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state.count() != 1 || state.last.Status != StatusOffline || state.last.BroadcasterID != "900000000000000002" {
		t.Fatalf("expected offline state recorded, got %+v (sets=%d)", state.last, state.count())
	}
}

func TestHandleOffline_StateError(t *testing.T) {
	state := &fakeState{err: errors.New("redis down")}
	h := &Handler{Targets: &fakeTargets{}, Poster: &fakePoster{}, State: state, Log: testLogger()}

	if err := h.HandleOffline(context.Background(), StreamOfflineEvent{BroadcasterUserID: "b1"}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestHandleOnline_NoStateStore_StillPosts(t *testing.T) {
	poster := &fakePoster{}
	h := &Handler{
		Targets: &fakeTargets{targets: []DiscordTarget{{Kind: TargetKindPersonal, ChannelID: "c1"}}},
		Poster:  poster,
		State:   nil,
		Log:     testLogger(),
	}

	if err := h.HandleOnline(context.Background(), testEvent()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(poster.all()) != 1 {
		t.Fatalf("expected 1 post, got %d", len(poster.all()))
	}
}
