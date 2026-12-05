package main

import (
	"log"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"pulsecheck/backend/handlers"
	"pulsecheck/backend/services"
	"pulsecheck/backend/storage"
)

func main() {
	store := storage.NewMemoryStore()
	checker := services.NewHealthChecker()
	endpointHandler := handlers.NewEndpointHandler(store, checker)

	router := gin.Default()

	router.Use(cors.New(cors.Config{
		AllowOrigins: []string{
			"http://localhost:5173",
			"http://127.0.0.1:5173",
			"http://localhost:3000",
			"http://127.0.0.1:3000",
		},
		AllowMethods:     []string{"GET", "POST", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	api := router.Group("/api")
	{
		api.GET("/health", endpointHandler.HealthCheck)
		api.GET("/endpoints", endpointHandler.ListEndpoints)
		api.POST("/endpoints", endpointHandler.CreateEndpoint)
		api.POST("/endpoints/check-all", endpointHandler.CheckAllEndpoints)
		api.POST("/endpoints/:id/check", endpointHandler.CheckEndpoint)
		api.DELETE("/endpoints/:id", endpointHandler.DeleteEndpoint)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("PulseCheck backend listening on http://localhost:%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
