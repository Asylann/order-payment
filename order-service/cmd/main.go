package main

import (
	"log"
	"net"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/Asylann/ap2_generated"
	"github.com/Asylann/order-service/internal/order/delivery"
	"github.com/Asylann/order-service/internal/order/repository"
	"github.com/Asylann/order-service/internal/order/usecase"
	"github.com/Asylann/order-service/pkg/db"
	"google.golang.org/grpc/reflection"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file, reading from environment variables")
	}

	pool, err := db.NewPostgresPool(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("DB connection failed: %v", err)
	}
	defer pool.Close()

	paymentAddr := os.Getenv("PAYMENT_SERVICE_ADDR")
	paymentConn, err := grpc.NewClient(paymentAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("Failed to dial Payment Service at %s: %v", paymentAddr, err)
	}
	defer paymentConn.Close()
	paymentClient := pb.NewPaymentServiceClient(paymentConn)

	repo := repository.NewPostgresRepository(pool)
	uc := usecase.NewOrderUseCase(repo, paymentClient)
	restHandler := delivery.NewRestHandler(uc)
	grpcHandler := delivery.NewOrderGRPCHandler(repo)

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

	router := gin.Default()
	router.POST("/orders", restHandler.CreateOrder)
	router.GET("/orders/:id", restHandler.GetOrder)
	router.PATCH("/orders/:id/cancel", restHandler.CancelOrder)
	router.GET("/revenue", restHandler.GetRevenueByCustomer)

	httpPort := os.Getenv("HTTP_PORT")
	log.Printf("Order Service HTTP listening on :%s", httpPort)
	if err := router.Run(":" + httpPort); err != nil {
		log.Fatalf("HTTP serve failed: %v", err)
	}
}
