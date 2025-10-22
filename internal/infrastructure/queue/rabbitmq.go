package queue

import (
	"context"
	"fmt"
	"sync"
	"time"

	"mission-control/internal/infrastructure/logger"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap/zapcore"
)

// RabbitMQManager implements QueueManager interface for RabbitMQ
type RabbitMQManager struct {
	config     *ConnectionConfig
	connection *amqp.Connection
	channel    *amqp.Channel
	logger     *logger.Logger
	mutex      sync.RWMutex
	closed     bool

	// Connection management
	connClosed chan *amqp.Error
	chanClosed chan *amqp.Error
}

// NewRabbitMQManager creates a new RabbitMQ manager instance
func NewRabbitMQManager(config *ConnectionConfig, log *logger.Logger) (*RabbitMQManager, error) {
	manager := &RabbitMQManager{
		config: config,
		logger: log,
		closed: false,
	}

	// Establish initial connection
	if err := manager.connect(); err != nil {
		return nil, fmt.Errorf("failed to establish RabbitMQ connection: %w", err)
	}

	return manager, nil
}

// connect establishes connection to RabbitMQ with retry logic
func (r *RabbitMQManager) connect() error {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	var err error

	// Retry connection with exponential backoff
	for attempt := 1; attempt <= r.config.RetryAttempts; attempt++ {
		r.logger.InfoWithFields("Attempting RabbitMQ connection",
			logger.Int("attempt", attempt),
			logger.String("url", maskURL(r.config.URL)),
		)

		// Create connection
		r.connection, err = amqp.DialConfig(r.config.URL, amqp.Config{
			Heartbeat: r.config.HeartbeatInterval,
			Dial:      amqp.DefaultDial(r.config.ConnectionTimeout),
		})

		if err == nil {
			// Create channel
			r.channel, err = r.connection.Channel()
			if err == nil {
				r.setupConnectionNotifications()
				r.logger.InfoWithFields("RabbitMQ connection established successfully")
				return nil
			}
		}

		r.logger.WarnWithFields("RabbitMQ connection failed, retrying",
			logger.Int("attempt", attempt),
			logger.Err(err),
		)

		if attempt < r.config.RetryAttempts {
			time.Sleep(r.config.RetryDelay * time.Duration(attempt))
		}
	}

	return fmt.Errorf("failed to connect to RabbitMQ after %d attempts: %w",
		r.config.RetryAttempts, err)
}

// setupConnectionNotifications sets up notifications for connection/channel closures
func (r *RabbitMQManager) setupConnectionNotifications() {
	r.connClosed = make(chan *amqp.Error)
	r.chanClosed = make(chan *amqp.Error)

	r.connection.NotifyClose(r.connClosed)
	r.channel.NotifyClose(r.chanClosed)

	// Start goroutine to handle reconnections
	go r.handleConnectionEvents()
}

// handleConnectionEvents monitors connection events and handles reconnections
func (r *RabbitMQManager) handleConnectionEvents() {
	for {
		select {
		case err := <-r.connClosed:
			if err != nil && !r.closed {
				r.logger.WarnWithFields("RabbitMQ connection closed, attempting reconnect",
					logger.Err(err))
				r.attemptReconnect()
			}
			return
		case err := <-r.chanClosed:
			if err != nil && !r.closed {
				r.logger.WarnWithFields("RabbitMQ channel closed, attempting reconnect",
					logger.Err(err))
				r.attemptReconnect()
			}
			return
		}
	}
}

// attemptReconnect attempts to reconnect to RabbitMQ
func (r *RabbitMQManager) attemptReconnect() {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	if r.closed {
		return
	}

	// Close existing connections
	if r.channel != nil {
		r.channel.Close()
	}
	if r.connection != nil {
		r.connection.Close()
	}

	// Wait before reconnecting
	time.Sleep(r.config.RetryDelay)

	// Attempt reconnection
	if err := r.connect(); err != nil {
		r.logger.ErrorWithFields("Failed to reconnect to RabbitMQ", logger.Err(err))
	}
}

// Publish implements Publisher interface
func (r *RabbitMQManager) Publish(ctx context.Context, queue string, message []byte, headers map[string]string) error {
	return r.PublishWithDelay(ctx, queue, message, headers, 0)
}

// PublishWithDelay implements Publisher interface with delay support
func (r *RabbitMQManager) PublishWithDelay(ctx context.Context, queue string, message []byte, headers map[string]string, delay time.Duration) error {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	if r.closed || r.channel == nil {
		return fmt.Errorf("RabbitMQ connection is closed")
	}

	// Ensure queue exists
	if err := r.ensureQueue(queue); err != nil {
		return fmt.Errorf("failed to ensure queue %s: %w", queue, err)
	}

	// Convert headers to AMQP table
	amqpHeaders := make(amqp.Table)
	for k, v := range headers {
		amqpHeaders[k] = v
	}

	// Add delay header if specified
	if delay > 0 {
		amqpHeaders["x-delay"] = int64(delay.Milliseconds())
	}

	// Create message
	msg := amqp.Publishing{
		Headers:      amqpHeaders,
		ContentType:  "application/json",
		Body:         message,
		DeliveryMode: amqp.Persistent, // Make message persistent
		Timestamp:    time.Now(),
		MessageId:    generateMessageID(),
	}

	// Publish message
	err := r.channel.PublishWithContext(
		ctx,
		"",    // exchange
		queue, // routing key
		false, // mandatory
		false, // immediate
		msg,
	)

	if err != nil {
		r.logger.LogQueueEvent(zapcore.ErrorLevel, queue, "publish_failed",
			"Failed to publish message",
			logger.Err(err),
			logger.Int("message_size", len(message)),
		)
		return fmt.Errorf("failed to publish message to queue %s: %w", queue, err)
	}

	r.logger.LogQueueEvent(zapcore.DebugLevel, queue, "message_published",
		"Message published successfully",
		logger.Int("message_size", len(message)),
		logger.String("message_id", msg.MessageId),
	)

	return nil
}

// Consume implements Consumer interface
func (r *RabbitMQManager) Consume(ctx context.Context, queue string, handler MessageHandler) error {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	if r.closed || r.channel == nil {
		return fmt.Errorf("RabbitMQ connection is closed")
	}

	// Ensure queue exists
	if err := r.ensureQueue(queue); err != nil {
		return fmt.Errorf("failed to ensure queue %s: %w", queue, err)
	}

	// Set QoS to process one message at a time
	if err := r.channel.Qos(1, 0, false); err != nil {
		return fmt.Errorf("failed to set QoS: %w", err)
	}

	// Start consuming
	msgs, err := r.channel.Consume(
		queue, // queue
		"",    // consumer tag
		false, // auto-ack
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,   // args
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer: %w", err)
	}

	r.logger.LogQueueEvent(zapcore.InfoLevel, queue, "consumer_started",
		"Started consuming messages")

	// Process messages
	for {
		select {
		case <-ctx.Done():
			r.logger.LogQueueEvent(zapcore.InfoLevel, queue, "consumer_stopped",
				"Consumer stopped due to context cancellation")
			return ctx.Err()
		case delivery, ok := <-msgs:
			if !ok {
				r.logger.LogQueueEvent(zapcore.WarnLevel, queue, "consumer_channel_closed",
					"Consumer channel closed")
				return fmt.Errorf("consumer channel closed")
			}

			// Process the message
			r.handleMessage(ctx, queue, delivery, handler)
		}
	}
}

// handleMessage processes an individual message
func (r *RabbitMQManager) handleMessage(ctx context.Context, queue string, delivery amqp.Delivery, handler MessageHandler) {
	// Convert AMQP delivery to our Message type
	headers := make(map[string]string)
	for k, v := range delivery.Headers {
		if str, ok := v.(string); ok {
			headers[k] = str
		}
	}

	msg := &Message{
		ID:          delivery.MessageId,
		Body:        delivery.Body,
		Headers:     headers,
		Queue:       queue,
		PublishedAt: delivery.Timestamp,
		Attempts:    1, // RabbitMQ doesn't track attempts by default
	}

	// Call the handler
	err := handler(ctx, msg)

	if err != nil {
		// Log error and reject message (will be requeued)
		r.logger.LogQueueEvent(zapcore.ErrorLevel, queue, "message_processing_failed",
			"Failed to process message",
			logger.Err(err),
			logger.String("message_id", delivery.MessageId),
		)

		if rejectErr := delivery.Reject(true); rejectErr != nil {
			r.logger.ErrorWithFields("Failed to reject message",
				logger.Err(rejectErr),
				logger.String("message_id", delivery.MessageId),
			)
		}
	} else {
		// Acknowledge successful processing
		if ackErr := delivery.Ack(false); ackErr != nil {
			r.logger.ErrorWithFields("Failed to acknowledge message",
				logger.Err(ackErr),
				logger.String("message_id", delivery.MessageId),
			)
		} else {
			r.logger.LogQueueEvent(zapcore.DebugLevel, queue, "message_processed",
				"Message processed successfully",
				logger.String("message_id", delivery.MessageId),
			)
		}
	}
}

// ensureQueue declares a queue if it doesn't exist
func (r *RabbitMQManager) ensureQueue(queueName string) error {
	_, err := r.channel.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	return err
}

// DeclareQueue implements QueueManager interface
func (r *RabbitMQManager) DeclareQueue(queue string, durable, autoDelete bool) error {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	if r.closed || r.channel == nil {
		return fmt.Errorf("RabbitMQ connection is closed")
	}

	_, err := r.channel.QueueDeclare(
		queue,      // name
		durable,    // durable
		autoDelete, // delete when unused
		false,      // exclusive
		false,      // no-wait
		nil,        // arguments
	)

	if err != nil {
		return fmt.Errorf("failed to declare queue %s: %w", queue, err)
	}

	r.logger.InfoWithFields("Queue declared",
		logger.String("queue", queue),
		logger.Bool("durable", durable),
		logger.Bool("auto_delete", autoDelete),
	)

	return nil
}

// Health implements QueueManager interface
func (r *RabbitMQManager) Health(ctx context.Context) error {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	if r.closed {
		return fmt.Errorf("RabbitMQ connection is closed")
	}

	if r.connection == nil || r.connection.IsClosed() {
		return fmt.Errorf("RabbitMQ connection is not established")
	}

	if r.channel == nil || r.channel.IsClosed() {
		return fmt.Errorf("RabbitMQ channel is not established")
	}

	return nil
}

// Close implements both Publisher and Consumer interfaces
func (r *RabbitMQManager) Close() error {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	if r.closed {
		return nil
	}

	r.closed = true

	var errs []error

	if r.channel != nil {
		if err := r.channel.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close channel: %w", err))
		}
	}

	if r.connection != nil {
		if err := r.connection.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close connection: %w", err))
		}
	}

	r.logger.InfoWithFields("RabbitMQ connection closed")

	if len(errs) > 0 {
		return fmt.Errorf("errors closing RabbitMQ: %v", errs)
	}

	return nil
}

// Helper functions

// maskURL masks sensitive information in URLs for logging
func maskURL(url string) string {
	if len(url) > 20 {
		return url[:10] + "****" + url[len(url)-6:]
	}
	return "****"
}

// generateMessageID generates a unique message ID
func generateMessageID() string {
	return fmt.Sprintf("msg_%d", time.Now().UnixNano())
}

// Factory functions for easier instantiation

// NewPublisher creates a new RabbitMQ publisher
func NewPublisher(url string, log *logger.Logger) (Publisher, error) {
	config := &ConnectionConfig{
		URL:               url,
		RetryAttempts:     3,
		RetryDelay:        5 * time.Second,
		ConnectionTimeout: 10 * time.Second,
		HeartbeatInterval: 10 * time.Second,
	}
	return NewRabbitMQManager(config, log)
}

// NewConsumer creates a new RabbitMQ consumer
func NewConsumer(url string, log *logger.Logger) (Consumer, error) {
	config := &ConnectionConfig{
		URL:               url,
		RetryAttempts:     3,
		RetryDelay:        5 * time.Second,
		ConnectionTimeout: 10 * time.Second,
		HeartbeatInterval: 10 * time.Second,
	}
	return NewRabbitMQManager(config, log)
}
