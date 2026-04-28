package main

import (
	"log"
	"net"
	"os"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"

	pb "github.com/Asylann/ap2_generated"
	"github.com/Asylann/payment-service/internal/payment/delivery"
	"github.com/Asylann/payment-service/internal/payment/repository"
	"github.com/Asylann/payment-service/internal/payment/usecase"
	"github.com/Asylann/payment-service/pkg/db"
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

	repo := repository.NewPostgresRepository(pool)
	uc := usecase.NewPaymentUseCase(repo)
	handler := delivery.NewPaymentGRPCHandler(uc)

	grpcPort := os.Getenv("GRPC_PORT")
	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatalf("Failed to listen on :%s: %v", grpcPort, err)
	}

	srv := grpc.NewServer(
		grpc.UnaryInterceptor(delivery.LoggingInterceptor),
	)
	pb.RegisterPaymentServiceServer(srv, handler)
	reflection.Register(srv)
	log.Printf("Payment Service gRPC listening on :%s", grpcPort)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}
