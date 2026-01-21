package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// Connected clients gauge
	ConnectedClients = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "presence_connected_clients_total",
		Help: "Total number of connected WebSocket clients",
	})

	// Active sessions gauge
	ActiveSessions = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "presence_active_sessions_total",
		Help: "Total number of active user sessions",
	})

	// Online users gauge
	OnlineUsers = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "presence_online_users_total",
		Help: "Total number of online users",
	})

	// WebSocket messages counter
	WSMessagesReceived = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "presence_ws_messages_received_total",
		Help: "Total number of WebSocket messages received by type",
	}, []string{"type"})

	// Heartbeat counter
	HeartbeatsReceived = promauto.NewCounter(prometheus.CounterOpts{
		Name: "presence_heartbeats_received_total",
		Help: "Total number of heartbeat messages received",
	})

	// Presence updates published
	PresenceUpdatesPublished = promauto.NewCounter(prometheus.CounterOpts{
		Name: "presence_updates_published_total",
		Help: "Total number of presence updates published",
	})

	// Connection duration histogram
	ConnectionDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "presence_connection_duration_seconds",
		Help:    "Duration of WebSocket connections in seconds",
		Buckets: prometheus.ExponentialBuckets(1, 2, 10),
	})

	// Message processing duration
	MessageProcessingDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "presence_message_processing_duration_seconds",
		Help:    "Duration of message processing in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"type"})
)
