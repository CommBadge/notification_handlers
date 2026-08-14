package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	routingOnline  = "twitch.online"
	routingOffline = "twitch.offline"
	routingRevoke  = "twitch.revoke"
)

// Consumer consumes twitch.* events from RabbitMQ and hands them to the
// Handler. It binds a single durable queue to the "twitch" topic exchange.
type Consumer struct {
	url      string
	exchange string
	queue    string
	handler  *Handler
	logger   *slog.Logger
}

func NewConsumer(cfg *Config, handler *Handler, logger *slog.Logger) *Consumer {
	return &Consumer{
		url:      cfg.RabbitURL,
		exchange: cfg.Exchange,
		queue:    cfg.Queue,
		handler:  handler,
		logger:   logger,
	}
}

func (c *Consumer) Run(ctx context.Context) error {
	conn, err := amqp.Dial(c.url)
	if err != nil {
		return fmt.Errorf("connect to rabbitmq: %w", err)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open rabbitmq channel: %w", err)
	}
	defer ch.Close()

	if err := ch.ExchangeDeclare(c.exchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %s: %w", c.exchange, err)
	}

	q, err := ch.QueueDeclare(c.queue, true, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("declare queue %s: %w", c.queue, err)
	}

	for _, key := range []string{routingOnline, routingOffline, routingRevoke} {
		if err := ch.QueueBind(q.Name, key, c.exchange, false, nil); err != nil {
			return fmt.Errorf("bind queue %s to %s/%s: %w", q.Name, c.exchange, key, err)
		}
	}

	deliveries, err := ch.Consume(q.Name, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume queue %s: %w", q.Name, err)
	}

	c.logger.Info("consumer started", "queue", q.Name, "exchange", c.exchange)

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("consumer shutting down")
			return nil
		case msg, ok := <-deliveries:
			if !ok {
				return errors.New("rabbitmq delivery channel closed")
			}
			c.handle(ctx, msg)
		}
	}
}

func (c *Consumer) handle(ctx context.Context, msg amqp.Delivery) {
	switch msg.RoutingKey {
	case routingOnline:
		var event StreamOnlineEvent
		if err := json.Unmarshal(msg.Body, &event); err != nil {
			c.logger.Error("malformed twitch.online event", "error", err)
			c.nack(msg)
			return
		}
		if err := c.handler.HandleOnline(ctx, event); err != nil {
			c.logger.Error("failed to handle twitch.online event",
				"error", err,
				"broadcaster_id", event.BroadcasterUserID,
			)
			c.nack(msg)
			return
		}
		c.ack(msg)

	case routingOffline:
		var event StreamOfflineEvent
		if err := json.Unmarshal(msg.Body, &event); err != nil {
			c.logger.Error("malformed twitch.offline event", "error", err)
			c.nack(msg)
			return
		}
		if err := c.handler.HandleOffline(ctx, event); err != nil {
			c.logger.Error("failed to handle twitch.offline event",
				"error", err,
				"broadcaster_id", event.BroadcasterUserID,
			)
			c.nack(msg)
			return
		}
		c.ack(msg)

	case routingRevoke:
		c.logger.Info("twitch.revoke received", "routing_key", msg.RoutingKey)
		c.ack(msg)

	default:
		c.logger.Warn("unhandled routing key", "routing_key", msg.RoutingKey)
		c.ack(msg)
	}
}

func (c *Consumer) ack(msg amqp.Delivery) {
	if err := msg.Ack(false); err != nil {
		c.logger.Error("failed to ack message", "error", err)
	}
}

func (c *Consumer) nack(msg amqp.Delivery) {
	if err := msg.Nack(false, false); err != nil {
		c.logger.Error("failed to nack message", "error", err)
	}
}
