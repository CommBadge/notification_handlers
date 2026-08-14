package main

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	RabbitURL       string
	Queue           string
	Exchange        string
	DatabaseURL     string
	DiscordBaseURL  string
	DiscordBotToken string
	RedisURL        string
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func LoadConfig() (*Config, error) {
	cfg := &Config{
		RabbitURL:       os.Getenv("RABBITMQ_URL"),
		Queue:           getenv("RABBITMQ_QUEUE", "discord_notifications"),
		Exchange:        getenv("RABBITMQ_EXCHANGE", "twitch"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		DiscordBaseURL:  strings.TrimSuffix(os.Getenv("DISCORD_BASE_URL"), "/"),
		DiscordBotToken: os.Getenv("DISCORD_BOT_TOKEN"),
		RedisURL:        getenv("REDIS_URL", "redis://localhost:6379"),
	}

	if cfg.RabbitURL == "" {
		return nil, fmt.Errorf("missing required environment variable: RABBITMQ_URL")
	}
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("missing required environment variable: DATABASE_URL")
	}
	if cfg.DiscordBaseURL == "" {
		return nil, fmt.Errorf("missing required environment variable: DISCORD_BASE_URL")
	}
	return cfg, nil
}
