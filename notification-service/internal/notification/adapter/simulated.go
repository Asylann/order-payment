package adapter

import (
	"context"
	"errors"
	"log"
	"math/rand"
	"time"
)

// SimulatedEmailSender simulates a real email provider with:
type SimulatedEmailSender struct{}

func NewSimulatedEmailSender() *SimulatedEmailSender {
	return &SimulatedEmailSender{}
}

// Send simulates network latency and random failures.
func (s *SimulatedEmailSender) Send(_ context.Context, to, subject, body string) error {
	// Simulate network latency
	time.Sleep(100 * time.Millisecond)

	if rand.Float32() < 0.3 {
		return errors.New("simulated transient provider error: connection refused")
	}

	log.Printf("[SimulatedEmail] Delivered to=%s subject=%q", to, subject)
	return nil
}
