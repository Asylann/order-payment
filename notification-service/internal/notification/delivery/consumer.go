package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Asylann/notification-service/internal/notification/model"
)

const (
	mainExchange = "payment.events"
	dlxExchange  = "payment.events.dlx"
	mainQueue    = "payment.completed"
	dlqQueue     = "payment.completed.dlq"
	routingKey   = "payment.completed"
	maxRetries   = 3
)

// RabbitMQConsumer wraps an AMQP connection and handles graceful shutdown.
type RabbitMQConsumer struct {
	conn    *amqp.Connection
	ch      *amqp.Channel
	useCase model.NotificationUseCase

	// In-memory retry counter per message_id (reset on success or DLQ).
	retries sync.Map
}

// NewRabbitMQConsumer connects, declares topology (idempotent), and returns a consumer.
func NewRabbitMQConsumer(amqpURL string, uc model.NotificationUseCase) (*RabbitMQConsumer, error) {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, fmt.Errorf("rabbitmq dial: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}

	if err := declareTopology(ch); err != nil {
		ch.Close()
		conn.Close()
		return nil, err
	}

	return &RabbitMQConsumer{conn: conn, ch: ch, useCase: uc}, nil
}

// declareTopology mirrors the publisher's topology declaration.
// Declaring existing exchanges/queues with identical args is a no-op in RabbitMQ.
func declareTopology(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(mainExchange, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare main exchange: %w", err)
	}
	if err := ch.ExchangeDeclare(dlxExchange, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare DLX exchange: %w", err)
	}
	if _, err := ch.QueueDeclare(mainQueue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange":    dlxExchange,
		"x-dead-letter-routing-key": routingKey,
	}); err != nil {
		return fmt.Errorf("declare main queue: %w", err)
	}
	if err := ch.QueueBind(mainQueue, routingKey, mainExchange, false, nil); err != nil {
		return fmt.Errorf("bind main queue: %w", err)
	}
	if _, err := ch.QueueDeclare(dlqQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare DLQ: %w", err)
	}
	if err := ch.QueueBind(dlqQueue, routingKey, dlxExchange, false, nil); err != nil {
		return fmt.Errorf("bind DLQ: %w", err)
	}
	return nil
}

// Start begins consuming messages. Blocks until ctx is cancelled.
func (c *RabbitMQConsumer) Start(ctx context.Context) error {
	// autoAck=false — we ACK only after successful processing.
	msgs, err := c.ch.Consume(mainQueue, "notification-service", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume: %w", err)
	}

	log.Println("[Consumer] Listening on queue:", mainQueue)

	for {
		select {
		case d, ok := <-msgs:
			if !ok {
				return fmt.Errorf("channel closed unexpectedly")
			}
			c.handle(ctx, d)

		case <-ctx.Done():
			log.Println("[Consumer] Context cancelled — stopping consumer loop")
			return nil
		}
	}
}

func (c *RabbitMQConsumer) handle(ctx context.Context, d amqp.Delivery) {
	var event model.PaymentEvent
	if err := json.Unmarshal(d.Body, &event); err != nil {
		log.Printf("[Consumer] Malformed message, sending to DLQ: %v", err)
		d.Nack(false, false) // requeue=false → DLQ
		return
	}

	err := c.useCase.Handle(ctx, event)
	if err == nil {
		// Success: ACK only after log.Printf in use case has executed.
		c.retries.Delete(event.MessageID)
		d.Ack(false)
		return
	}

	// Failure: apply retry logic.
	raw, _ := c.retries.LoadOrStore(event.MessageID, int64(0))
	count := raw.(int64) + 1
	c.retries.Store(event.MessageID, count)

	if count >= maxRetries {
		log.Printf("[Consumer] Max retries (%d) reached for msg_id=%s — sending to DLQ", maxRetries, event.MessageID)
		c.retries.Delete(event.MessageID)
		d.Nack(false, false) // requeue=false → dead-letter exchange → DLQ
	} else {
		log.Printf("[Consumer] Retry %d/%d for msg_id=%s: %v", count, maxRetries, event.MessageID, err)
		d.Nack(false, true) // requeue=true — try again
	}
}

// Close shuts down the channel first, then the connection — as required by AMQP spec.
func (c *RabbitMQConsumer) Close() {
	log.Println("[Consumer] Graceful shutdown: closing channel...")
	if err := c.ch.Close(); err != nil {
		log.Printf("[Consumer] channel close: %v", err)
	}
	log.Println("[Consumer] Graceful shutdown: closing connection...")
	if err := c.conn.Close(); err != nil {
		log.Printf("[Consumer] connection close: %v", err)
	}
}
