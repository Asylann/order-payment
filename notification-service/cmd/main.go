package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"github.com/Asylann/notification-service/internal/notification/adapter"
	notifcache "github.com/Asylann/notification-service/internal/notification/cache"
	"github.com/Asylann/notification-service/internal/notification/delivery"
	"github.com/Asylann/notification-service/internal/notification/model"
	"github.com/Asylann/notification-service/internal/notification/usecase"
	"github.com/Asylann/notification-service/pkg/db"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file, reading from environment variables")
	}

	// --- Postgres (kept for notification_db / processed_messages historical record) ---
	pool, err := db.NewPostgresPool(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("DB connection failed: %v", err)
	}
	defer pool.Close()

	// --- Redis ---
	redisOpts, err := redis.ParseURL(os.Getenv("REDIS_URL"))
	if err != nil {
		log.Fatalf("Invalid REDIS_URL: %v", err)
	}
	rdb := redis.NewClient(redisOpts)
	defer rdb.Close()

	idempotencyTTLHours, _ := strconv.Atoi(os.Getenv("IDEMPOTENCY_TTL_HOURS"))
	if idempotencyTTLHours <= 0 {
		idempotencyTTLHours = 24
	}
	idempotencyTTL := time.Duration(idempotencyTTLHours) * time.Hour

	// --- Email Sender: switch via PROVIDER_MODE env var ---
	var sender model.EmailSender
	providerMode := os.Getenv("PROVIDER_MODE")
	switch providerMode {
	case "REAL":
		sender = adapter.NewRealSMTPSender()
		log.Println("[Notification] Email provider: REAL (SMTP)")
	default:
		sender = adapter.NewSimulatedEmailSender()
		log.Println("[Notification] Email provider: SIMULATED (random failures + backoff)")
	}

	// --- Wire layers ---
	idempotencyRepo := notifcache.NewRedisIdempotencyRepo(rdb, idempotencyTTL)
	uc := usecase.NewNotificationUseCase(idempotencyRepo, sender)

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

	if err := consumer.Start(ctx); err != nil {
		log.Printf("[Notification] Consumer stopped: %v", err)
	}

	consumer.Close()
	log.Println("[Notification] Shutdown complete")
}
