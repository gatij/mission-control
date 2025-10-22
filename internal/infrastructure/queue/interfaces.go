package queue

import (
	"context"
	"time"
)

// Message represents a message in the queue system
type Message struct {
	ID          string            `json:"id"`
	Body        []byte            `json:"body"`
	Headers     map[string]string `json:"headers"`
	Queue       string            `json:"queue"`
	PublishedAt time.Time         `json:"published_at"`
	Attempts    int               `json:"attempts"`
}

// Publisher defines the interface for publishing messages to queues
type Publisher interface {
	// Publish sends a message to the specified queue
	Publish(ctx context.Context, queue string, message []byte, headers map[string]string) error

	// PublishWithDelay sends a message with a delay
	PublishWithDelay(ctx context.Context, queue string, message []byte, headers map[string]string, delay time.Duration) error

	// Close closes the publisher connection
	Close() error
}

// Consumer defines the interface for consuming messages from queues
type Consumer interface {
	// Consume starts consuming messages from the specified queue
	// The handler function is called for each message
	// Return nil from handler to acknowledge the message
	// Return error from handler to reject/requeue the message
	Consume(ctx context.Context, queue string, handler MessageHandler) error

	// Close closes the consumer connection
	Close() error
}

// MessageHandler is a function type for handling consumed messages
type MessageHandler func(ctx context.Context, msg *Message) error

// QueueManager combines Publisher and Consumer interfaces
type QueueManager interface {
	Publisher
	Consumer

	// Health checks if the queue connection is healthy
	Health(ctx context.Context) error

	// DeclareQueue ensures a queue exists with the given configuration
	DeclareQueue(queue string, durable, autoDelete bool) error
}

// ConnectionConfig holds queue connection configuration
type ConnectionConfig struct {
	URL               string
	RetryAttempts     int
	RetryDelay        time.Duration
	ConnectionTimeout time.Duration
	HeartbeatInterval time.Duration
}

// QueueConfig holds queue-specific configuration
type QueueConfig struct {
	Name       string
	Durable    bool
	AutoDelete bool
	Exclusive  bool
	NoWait     bool
	Args       map[string]interface{}
}
