# notification_handlers
Monitors queues for notifications dispatch (Discord going live and Twitch auto-shoutouts).

## What it does today
Consumes `twitch.online` events from RabbitMQ (topic exchange `twitch`) and
posts a go-live message to Discord for:

1. The streamer's own configured notification channel (`users.notification_discord_channel_id`).
2. The live channel of every community the streamer is a member of that has
   one configured (`communities.live_channel_id`, in `communities.discord_guild_id`).

It also maintains the broadcaster's stream state (online/offline) in redis so
other notification handlers can look up whether a user is currently streaming.

`twitch.revoke` messages are acknowledged and ignored.

## Stream state
Both `twitch.online` and `twitch.offline` update a per-broadcaster record in
redis at `commbadge:stream:{broadcaster_user_id}` (JSON:

```json
{"status":"online","broadcaster_user_id":"...","broadcaster_user_login":"...","broadcaster_user_name":"...","started_at":"...","updated_at":"..."}
```

- Repeated `twitch.online` events keep the original `started_at` (the mock
  re-delivers them on a timer) and roll the TTL forward (`onlineTTL`).
- `twitch.offline` stores `"status":"offline"` with no `started_at`.
- Keys expire after ~24h, so a streamer who misses an offline event still
  stops showing as online shortly after their stream.

## Configuration (environment)
| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `RABBITMQ_URL` | yes | – | RabbitMQ connection string, e.g. `amqp://guest:guest@localhost:5672` |
| `DATABASE_URL` | yes | – | CommBadge postgres connection string |
| `DISCORD_BASE_URL` | yes | – | Discord API base URL (`http://discord_mock:8082` in dev) |
| `DISCORD_BOT_TOKEN` | no | – | Bot token; sent as `Authorization: Bot <token>`. Omit in dev against the mock. |
| `REDIS_URL` | no | `redis://localhost:6379` | Redis for stream state; use a dedicated DB (e.g. `/6`) |
| `RABBITMQ_QUEUE` | no | `discord_notifications` | Queue name for the consumer |
| `RABBITMQ_EXCHANGE` | no | `twitch` | Topic exchange name |

## Running
```
go run .
```

The queue is bound to the same `twitch` topic exchange that
`twitch_api_handler` publishes to (routing keys `twitch.online`,
`twitch.offline`, `twitch.revoke`), so no extra wiring is required beyond
pointing both services at the same RabbitMQ instance.
