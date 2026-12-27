package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"pulsecheck/backend/auth"
	"pulsecheck/backend/handlers"
	"pulsecheck/backend/models"
	"pulsecheck/backend/services"
	"pulsecheck/backend/storage"
)

func main() {
	secret := []byte(os.Getenv("JWT_SECRET"))
	if len(secret) < 32 {
		log.Fatal("JWT_SECRET must be set to at least 32 characters")
	}
	databasePath := os.Getenv("DB_PATH")
	if databasePath == "" {
		databasePath = "pulsecheck.db"
	}
	store, err := storage.OpenSQLite(databasePath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer store.Close()

	checker := services.NewHealthChecker()
	alerts := services.NewAlertManager(checker)
	endpointHandler := handlers.NewEndpointHandler(store, checker, func(ctx context.Context, endpoint models.Endpoint, result models.CheckResult) {
		services.LogAlertFailure(alerts.Notify(ctx, endpoint, result))
	})
	router := buildRouter(store, secret, endpointHandler)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		runScheduler(ctx, endpointHandler, store)
	}()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP server shutdown failed: %v", err)
		}
	}()
	log.Printf("PulseCheck backend listening on http://localhost:%s", port)
	serverErr := server.ListenAndServe()
	stop()
	<-schedulerDone
	if serverErr != nil && !errors.Is(serverErr, http.ErrServerClosed) {
		log.Fatalf("Failed to start server: %v", serverErr)
	}
}

func buildRouter(store *storage.SQLiteStore, secret []byte, endpointHandler *handlers.EndpointHandler) *gin.Engine {
	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.ReleaseMode
	}
	gin.SetMode(mode)
	router := gin.New()
	router.SetTrustedProxies(nil)
	router.Use(gin.Logger(), gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		c.Next()
	})
	origins := strings.Split(os.Getenv("FRONTEND_ORIGINS"), ",")
	if len(origins) == 1 && strings.TrimSpace(origins[0]) == "" {
		origins = []string{
			"http://localhost:5173", "http://127.0.0.1:5173",
			"http://localhost:3000", "http://127.0.0.1:3000",
		}
	}
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	router.Use(cors.New(cors.Config{
		AllowOrigins:     origins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length", "Retry-After"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	authHandler := handlers.NewAuthHandler(store, secret)
	api := router.Group("/api")
	api.GET("/health", endpointHandler.HealthCheck)
	authRoutes := api.Group("/auth")
	authRoutes.Use(auth.RateLimit(10, time.Minute))
	authRoutes.POST("/register", authHandler.Register)
	authRoutes.POST("/login", authHandler.Login)

	protected := api.Group("")
	protected.Use(auth.RequireJWT(secret), auth.RateLimit(120, time.Minute))
	protected.GET("/auth/me", authHandler.Me)
	protected.GET("/endpoints", endpointHandler.ListEndpoints)
	protected.POST("/endpoints", endpointHandler.CreateEndpoint)
	protected.POST("/endpoints/check-all", endpointHandler.CheckAllEndpoints)
	protected.GET("/endpoints/:id/history", endpointHandler.EndpointHistory)
	protected.POST("/endpoints/:id/check", endpointHandler.CheckEndpoint)
	protected.PUT("/endpoints/:id", endpointHandler.UpdateEndpoint)
	protected.DELETE("/endpoints/:id", endpointHandler.DeleteEndpoint)
	return router
}

const historyRetention = 30 * 24 * time.Hour

func runScheduler(ctx context.Context, handler *handlers.EndpointHandler, store *storage.SQLiteStore) {
	prune := func() {
		if _, err := store.PruneChecks(time.Now().Add(-historyRetention)); err != nil {
			log.Printf("Could not delete old check history: %v", err)
		}
	}
	prune()
	defer handler.Wait() // let running checks and alerts finish before the database is closed
	due, cleanup := time.NewTicker(5*time.Second), time.NewTicker(time.Hour)
	defer due.Stop()
	defer cleanup.Stop()
	handler.CheckScheduled(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-due.C:
			handler.CheckScheduled(ctx)
		case <-cleanup.C:
			prune()
		}
	}
}
