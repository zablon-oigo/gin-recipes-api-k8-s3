package main

import (
	"context"
	"gin-recipes-api/config"
	"gin-recipes-api/handlers"
	"gin-recipes-api/repositories"
	"gin-recipes-api/routes"
	"gin-recipes-api/storage"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"fmt"
)

var totalRequests = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Number of incoming requests",
	},
	[]string{"path"},
)

var totalHTTPMethods = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Name: "http_methods_total",
		Help: "Number of requests per HTTP method",
	},
	[]string{"method"},
)

var httpDuration = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Name: "http_response_time_seconds",
		Help: "Duration of HTTP requests",
	},
	[]string{"path"},
)

func main() {
	fmt.Println("API KEY configured:", os.Getenv("API_KEY") != "")
	mongoClient, db, err := config.ConnectMongoDB()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	objectStore, err := storage.NewSeaweedFS(ctx)
	if err != nil {
		log.Fatal("Failed to initialize SeaweedFS: ", err)
	}

	log.Println("Connected to SeaweedFS")

	redisClient, err := config.ConnectRedis()
	if err != nil {
		_ = mongoClient.Disconnect(context.Background())
		log.Fatal(err)
	}
	userRepository := repositories.NewUserRepository(db)
	recipeRepository := repositories.NewRecipeRepository(db)

	authHandler := handlers.NewAuthHandler(userRepository, redisClient)
	recipeHandler := handlers.NewRecipeHandler(
		recipeRepository,
		redisClient,
		objectStore,
	)

	router := routes.SetupRoutes(recipeHandler, authHandler, redisClient)

	prometheus.Register(totalRequests)
	prometheus.Register(totalHTTPMethods)
	prometheus.Register(httpDuration)

	server := &http.Server{
		Addr:         ":8443", // 8080
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Println("API running at http://localhost:8443")

		if err := server.ListenAndServeTLS("certs/localhost.crt", "certs/localhost.key"); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	<-quit

	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Println("HTTP shutdown error:", err)
	}

	if err := redisClient.Close(); err != nil {
		log.Println("Redis shutdown error:", err)
	}

	if err := mongoClient.Disconnect(ctx); err != nil {
		log.Println("MongoDB shutdown error:", err)
	}

	log.Println("Application stopped")
}
