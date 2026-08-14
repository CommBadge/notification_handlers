package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := LoadConfig()
	if err != nil {
		slog.Error("fatal error", "error", err)
		os.Exit(1)
	}

	logger := slog.Default()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to create database pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		logger.Error("invalid REDIS_URL", "error", err)
		os.Exit(1)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()

	handler := &Handler{
		Targets: NewPGTargets(pool),
		Poster:  NewDiscordPoster(cfg.DiscordBaseURL, cfg.DiscordBotToken),
		State:   NewRedisStreamState(redisClient),
		Log:     logger,
	}

	consumer := NewConsumer(cfg, handler, logger)
	if err := consumer.Run(ctx); err != nil {
		logger.Error("consumer failed", "error", err)
		os.Exit(1)
	}
}
