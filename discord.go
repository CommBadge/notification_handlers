package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Poster posts a message to a Discord channel.
type Poster interface {
	PostMessage(ctx context.Context, channelID, content string) error
}

// DiscordPoster posts messages to a Discord API endpoint (or the discord_mock
// used in development).
type DiscordPoster struct {
	BaseURL  string
	BotToken string
	Client   *http.Client
}

func NewDiscordPoster(baseURL, botToken string) *DiscordPoster {
	return &DiscordPoster{
		BaseURL:  baseURL,
		BotToken: botToken,
		Client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (p *DiscordPoster) PostMessage(ctx context.Context, channelID, content string) error {
	body, err := json.Marshal(map[string]string{"content": content})
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/api/channels/"+channelID+"/messages", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if p.BotToken != "" {
		req.Header.Set("Authorization", "Bot "+p.BotToken)
	}

	resp, err := p.Client.Do(req)
	if err != nil {
		return fmt.Errorf("post message: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("discord returned %s", resp.Status)
	}
	return nil
}
