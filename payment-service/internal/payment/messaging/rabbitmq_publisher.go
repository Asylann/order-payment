package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Asylann/payment-service/internal/payment/model"
)

const (
	mainExchange = "payment.events"
	dlxExchange  = "payment.events.dlx"
	mainQueue    = "payment.completed"
	dlqQueue     = "payment.completed.dlq"
	routingKey   = "payment.completed"
)

// RabbitMQPublisher implements model.EventPublisher using amqp091-go.
type RabbitMQPublisher struct {
	conn *amqp.Connection
	ch   *amqp.Channel
}

// NewRabbitMQPublisher connects, declares all durable exchanges/queues, and returns a publisher.
func NewRabbitMQPublisher(amqpURL string) (*RabbitMQPublisher, error) {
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

	log.Println("[RabbitMQ] Publisher ready — exchange:", mainExchange)
	return &RabbitMQPublisher{conn: conn, ch: ch}, nil
}

// declareTopology declares the main exchange, DLX exchange, main queue (with DLX args), and DLQ.
func declareTopology(ch *amqp.Channel) error {
	// Main exchange
	if err := ch.ExchangeDeclare(mainExchange, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare main exchange: %w", err)
	}
	// Dead-letter exchange
	if err := ch.ExchangeDeclare(dlxExchange, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare DLX exchange: %w", err)
	}

	// Main queue — messages that are Nack'd with requeue=false go to the DLX.
	_, err := ch.QueueDeclare(mainQueue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange":     dlxExchange,
		"x-dead-letter-routing-key":  routingKey,
	})
	if err != nil {
		return fmt.Errorf("declare main queue: %w", err)
	}
	if err := ch.QueueBind(mainQueue, routingKey, mainExchange, false, nil); err != nil {
		return fmt.Errorf("bind main queue: %w", err)
	}

	// Dead-letter queue
	if _, err := ch.QueueDeclare(dlqQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare DLQ: %w", err)
	}
	if err := ch.QueueBind(dlqQueue, routingKey, dlxExchange, false, nil); err != nil {
		return fmt.Errorf("bind DLQ: %w", err)
	}

	return nil
}

// PublishPaymentCompleted JSON-encodes a PaymentEvent and publishes it as a persistent message.
func (p *RabbitMQPublisher) PublishPaymentCompleted(_ context.Context, event model.PaymentEvent) error {
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	err = p.ch.Publish(mainExchange, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent, // survives broker restart
		MessageId:    event.MessageID,
		Body:         body,
	})
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	log.Printf("[RabbitMQ] Published payment.completed for order %s (msg_id=%s)", event.OrderID, event.MessageID)
	return nil
}

// Close shuts down the channel then the connection — in that order.
func (p *RabbitMQPublisher) Close() error {
	if err := p.ch.Close(); err != nil {
		log.Printf("[RabbitMQ] channel close error: %v", err)
	}
	return p.conn.Close()
}
