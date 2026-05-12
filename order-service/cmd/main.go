package main

import (
	"log"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"

	pb "github.com/Asylann/ap2_generated"
	ordercache "github.com/Asylann/order-service/internal/order/cache"
	"github.com/Asylann/order-service/internal/order/delivery"
	"github.com/Asylann/order-service/internal/order/repository"
	"github.com/Asylann/order-service/internal/order/usecase"
	"github.com/Asylann/order-service/pkg/db"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file, reading from environment variables")
	}

	// --- Postgres ---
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

	// --- Cache config from env ---
	cacheTTLSec, _ := strconv.Atoi(os.Getenv("CACHE_TTL_SECONDS"))
	if cacheTTLSec <= 0 {
		cacheTTLSec = 300 // default 5 minutes
	}
	cacheTTL := time.Duration(cacheTTLSec) * time.Second

	rateLimitRPM, _ := strconv.Atoi(os.Getenv("RATE_LIMIT_RPM"))
	if rateLimitRPM <= 0 {
		rateLimitRPM = 10
	}

	// --- Payment gRPC client ---
	paymentAddr := os.Getenv("PAYMENT_SERVICE_ADDR")
	paymentConn, err := grpc.NewClient(paymentAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("Failed to dial Payment Service at %s: %v", paymentAddr, err)
	}
	defer paymentConn.Close()
	paymentClient := pb.NewPaymentServiceClient(paymentConn)

	// --- Wire layers ---
	orderCache := ordercache.NewRedisOrderCache(rdb)
	repo := repository.NewPostgresRepository(pool)
	uc := usecase.NewOrderUseCase(repo, paymentClient, orderCache, cacheTTL)
	restHandler := delivery.NewRestHandler(uc)
	grpcHandler := delivery.NewOrderGRPCHandler(repo)

	// --- gRPC server (background) ---
	grpcPort := os.Getenv("GRPC_PORT")
	go func() {
		lis, err := net.Listen("tcp", ":"+grpcPort)
		if err != nil {
			log.Fatalf("gRPC listen failed on :%s: %v", grpcPort, err)
		}
		grpcSrv := grpc.NewServer()
		pb.RegisterOrderServiceServer(grpcSrv, grpcHandler)
		reflection.Register(grpcSrv)
		log.Printf("Order Service gRPC listening on :%s", grpcPort)
		if err := grpcSrv.Serve(lis); err != nil {
			log.Fatalf("gRPC serve failed: %v", err)
		}
	}()

	// --- HTTP server with rate limiter middleware ---
	router := gin.Default()
	router.Use(delivery.RateLimiterMiddleware(rdb, rateLimitRPM))

	router.POST("/orders", restHandler.CreateOrder)
	router.GET("/orders/:id", restHandler.GetOrder)
	router.PATCH("/orders/:id/cancel", restHandler.CancelOrder)
	router.GET("/revenue", restHandler.GetRevenueByCustomer)

	httpPort := os.Getenv("HTTP_PORT")
	log.Printf("Order Service HTTP listening on :%s (rate limit: %d req/min)", httpPort, rateLimitRPM)
	if err := router.Run(":" + httpPort); err != nil {
		log.Fatalf("HTTP serve failed: %v", err)
	}
}
