package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"

	"github.com/Asylann/notification-service/internal/notification/delivery"
	"github.com/Asylann/notification-service/internal/notification/repository"
	"github.com/Asylann/notification-service/internal/notification/usecase"
	"github.com/Asylann/notification-service/pkg/db"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file, reading from environment variables")
	}

	// --- Database ---
	pool, err := db.NewPostgresPool(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("DB connection failed: %v", err)
	}
	defer pool.Close()

	// --- Wire layers ---
	repo := repository.NewPostgresRepository(pool)
	uc := usecase.NewNotificationUseCase(repo)

	// --- RabbitMQ Consumer ---
	consumer, err := delivery.NewRabbitMQConsumer(os.Getenv("RABBITMQ_URL"), uc)
	if err != nil {
		log.Fatalf("RabbitMQ consumer setup failed: %v", err)
	}

	// --- Graceful shutdown via OS signals ---
	ctx, cancel := context.WithCancel(context.Background())
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-quit
		log.Printf("[Notification] Received signal %v — initiating graceful shutdown", sig)
		cancel()
	}()

	// Start blocks until ctx is cancelled.
	if err := consumer.Start(ctx); err != nil {
		log.Printf("[Notification] Consumer stopped: %v", err)
	}

	// Graceful shutdown: channel closed before connection (enforced inside consumer.Close).
	consumer.Close()
	log.Println("[Notification] Shutdown complete")
}
