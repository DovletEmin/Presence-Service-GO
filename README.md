# Presence Service

Professional real-time user presence tracking microservice built with Go, WebSocket, and Redis.

## Features

- ✅ **Real-time WebSocket connections** - Bidirectional communication with clients
- ✅ **Heartbeat mechanism** - 30-second intervals with automatic timeout detection
- ✅ **Multi-session support** - Track multiple devices per user (web, mobile, desktop)
- ✅ **Presence states** - Online, Offline, Away, Idle, In Call
- ✅ **Activity tracking** - Ephemeral activities like typing indicators
- ✅ **Redis pub/sub** - Efficient fan-out for presence updates
- ✅ **Session management** - Automatic cleanup of expired sessions
- ✅ **Prometheus metrics** - Built-in monitoring and observability
- ✅ **Clean Architecture** - DDD patterns with clear separation of concerns
- ✅ **Docker support** - Easy deployment with Docker Compose
- ✅ **Graceful shutdown** - Proper cleanup and connection handling

## Architecture

```
├── cmd/
│   └── server/          # Application entry point
├── config/              # Configuration management
├── internal/
│   ├── domain/          # Domain models and interfaces
│   ├── repository/      # Data persistence layer
│   │   └── redis/       # Redis implementation
│   ├── service/         # Business logic
│   ├── websocket/       # WebSocket handling
│   │   ├── client.go    # WebSocket client
│   │   ├── hub.go       # Connection hub
│   │   └── handler.go   # HTTP handler
│   └── metrics/         # Prometheus metrics
├── Dockerfile
├── docker-compose.yml
└── Makefile
```

## Design Patterns Used

1. **Repository Pattern** - Abstraction over data access
2. **Dependency Injection** - Loose coupling between components
3. **Hub Pattern** - Central coordination of WebSocket connections
4. **Pub/Sub Pattern** - Event-driven architecture with Redis
5. **Clean Architecture** - Clear separation of concerns (Domain, Service, Repository)
6. **Factory Pattern** - Object creation in repositories and services
7. **Observer Pattern** - Client subscriptions to presence updates

## Quick Start

### Prerequisites

- Go 1.21+
- Redis 7+
- Docker & Docker Compose (optional)

### Using Docker Compose (Recommended)

```bash
# Start all services
docker-compose up -d

# View logs
docker-compose logs -f

# Stop services
docker-compose down
```

### Local Development

```bash
# 1. Install dependencies
make deps

# 2. Create .env file
cp .env.example .env

# 3. Start Redis
docker run -d -p 6379:6379 redis:7-alpine

# 4. Run the service
make run
```

## Configuration

Edit `.env` file:

```env
# Server
SERVER_HOST=0.0.0.0
SERVER_PORT=8080

# Redis
REDIS_HOST=localhost
REDIS_PORT=6379

# Presence
HEARTBEAT_INTERVAL=30      # Heartbeat interval in seconds
HEARTBEAT_TIMEOUT=90       # Timeout threshold in seconds
MAX_SESSIONS_PER_USER=10   # Maximum concurrent sessions
CLEANUP_INTERVAL=60        # Session cleanup interval in seconds

# Logging
LOG_LEVEL=info

# Metrics
METRICS_ENABLED=true
METRICS_PORT=9090
```

## API Endpoints

### WebSocket Connection

```
ws://localhost:8080/ws?user_id=USER_ID
```

### HTTP Endpoints

- `GET /health` - Health check
- `GET /stats` - Service statistics
- `GET /metrics` - Prometheus metrics (port 9090)

## WebSocket Protocol

### Message Types

All messages follow this structure:

```json
{
  "type": "message_type",
  "data": {},
  "timestamp": 1234567890,
  "request_id": "optional-id"
}
```

### Client to Server Messages

#### 1. Heartbeat

```json
{
  "type": "heartbeat",
  "data": {
    "session_id": "session-id"
  }
}
```

**Send every 30 seconds to maintain connection**

#### 2. Presence Update

```json
{
  "type": "presence_update",
  "data": {
    "status": "away"
  }
}
```

Status values: `online`, `offline`, `away`, `idle`, `in_call`

#### 3. Activity Update

```json
{
  "type": "activity_update",
  "data": {
    "activity": "typing",
    "channel_id": "channel-123"
  }
}
```

#### 4. Subscribe to Presence

```json
{
  "type": "subscribe",
  "data": {
    "user_ids": ["user1", "user2", "user3"]
  }
}
```

#### 5. Unsubscribe from Presence

```json
{
  "type": "unsubscribe",
  "data": {
    "user_ids": ["user1"]
  }
}
```

### Server to Client Messages

#### Presence Update

```json
{
  "type": "presence_update",
  "data": {
    "user_id": "user1",
    "status": "online",
    "previous_status": "offline",
    "timestamp": "2026-01-21T10:00:00Z"
  }
}
```

#### Acknowledgment

```json
{
  "type": "ack",
  "request_id": "your-request-id"
}
```

#### Error

```json
{
  "type": "error",
  "data": {
    "code": "ERROR_CODE",
    "message": "Error description"
  }
}
```

## Client Example (JavaScript)

```javascript
const ws = new WebSocket("ws://localhost:8080/ws?user_id=user123");

ws.onopen = () => {
  console.log("Connected");

  // Start heartbeat
  setInterval(() => {
    ws.send(
      JSON.stringify({
        type: "heartbeat",
        data: { session_id: sessionId },
        timestamp: Date.now(),
      }),
    );
  }, 30000);

  // Subscribe to friends' presence
  ws.send(
    JSON.stringify({
      type: "subscribe",
      data: { user_ids: ["friend1", "friend2"] },
      timestamp: Date.now(),
    }),
  );
};

ws.onmessage = (event) => {
  const message = JSON.parse(event.data);

  if (message.type === "presence_update") {
    console.log(`User ${message.data.user_id} is now ${message.data.status}`);
  }
};

// Update your status
function updateStatus(status) {
  ws.send(
    JSON.stringify({
      type: "presence_update",
      data: { status },
      timestamp: Date.now(),
    }),
  );
}

// Send typing indicator
function sendTyping(channelId) {
  ws.send(
    JSON.stringify({
      type: "activity_update",
      data: {
        activity: "typing",
        channel_id: channelId,
      },
      timestamp: Date.now(),
    }),
  );
}
```

## Client Example (Go)

```go
package main

import (
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

func main() {
	// Connect
	conn, _, err := websocket.DefaultDialer.Dial(
		"ws://localhost:8080/ws?user_id=user123", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	// Start heartbeat
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			msg := map[string]interface{}{
				"type":      "heartbeat",
				"timestamp": time.Now().Unix(),
			}
			conn.WriteJSON(msg)
		}
	}()

	// Subscribe to presence
	subscribeMsg := map[string]interface{}{
		"type": "subscribe",
		"data": map[string]interface{}{
			"user_ids": []string{"friend1", "friend2"},
		},
		"timestamp": time.Now().Unix(),
	}
	conn.WriteJSON(subscribeMsg)

	// Read messages
	for {
		var msg map[string]interface{}
		err := conn.ReadJSON(&msg)
		if err != nil {
			log.Println("Read error:", err)
			return
		}

		if msg["type"] == "presence_update" {
			data := msg["data"].(map[string]interface{})
			log.Printf("User %s is now %s\n",
				data["user_id"], data["status"])
		}
	}
}
```

## Monitoring

### Prometheus Metrics

Available at `http://localhost:9090/metrics`:

- `presence_connected_clients_total` - Total connected clients
- `presence_active_sessions_total` - Total active sessions
- `presence_online_users_total` - Total online users
- `presence_ws_messages_received_total` - Messages received by type
- `presence_heartbeats_received_total` - Total heartbeats
- `presence_updates_published_total` - Total presence updates
- `presence_connection_duration_seconds` - Connection duration histogram
- `presence_message_processing_duration_seconds` - Message processing time

## Development

```bash
# Run tests
make test

# Run tests with coverage
make test-coverage

# Run linter
make lint

# Build binary
make build

# Clean build artifacts
make clean
```

## Deployment

### Docker

```bash
# Build image
make docker-build

# Run with Docker Compose
make docker-run

# View logs
make docker-logs

# Stop
make docker-stop
```

### Kubernetes

Create Kubernetes manifests for deployment, service, and configmap based on your cluster requirements.

## Performance Considerations

- **Horizontal Scaling**: Multiple instances can run behind a load balancer
- **Redis Cluster**: Use Redis Cluster for high availability
- **Connection Pooling**: WebSocket connections are efficiently managed
- **Heartbeat Optimization**: Configurable intervals to balance load
- **Memory Management**: Automatic cleanup of expired sessions

## Security Considerations

⚠️ **Important for Production**:

1. **Authentication**: Implement JWT or OAuth2 token validation
2. **Origin Checking**: Configure allowed origins in WebSocket upgrader
3. **Rate Limiting**: Add rate limiting for WebSocket messages
4. **TLS/SSL**: Use WSS (WebSocket Secure) in production
5. **Input Validation**: Validate all incoming messages
6. **Session Management**: Implement proper session token rotation

## Troubleshooting

### Connection Issues

- Ensure Redis is running and accessible
- Check firewall rules for ports 8080, 9090, 6379
- Verify environment variables in `.env`

### High Memory Usage

- Reduce `MAX_SESSIONS_PER_USER`
- Decrease `HEARTBEAT_TIMEOUT`
- Increase `CLEANUP_INTERVAL` frequency

### Missing Heartbeats

- Check client-side heartbeat implementation
- Verify network stability
- Adjust `HEARTBEAT_TIMEOUT` if needed

## License

MIT License

## Contributing

1. Fork the repository
2. Create a feature branch
3. Commit your changes
4. Push to the branch
5. Create a Pull Request

## Support

For issues and questions:

- Open an issue on GitHub
- Check existing documentation
- Review logs for error messages

---

Built with ❤️ using Go, WebSocket, and Redis
