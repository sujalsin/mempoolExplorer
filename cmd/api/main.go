package main

import (
	"context"
	"mempool-explorer/cmd/api/graph"
	"mempool-explorer/internal/config"
	"mempool-explorer/internal/database"
	"mempool-explorer/internal/redis"
	"mempool-explorer/internal/tracing"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

func main() {
	cfg := config.LoadConfig()

	// Initialize tracing
	tp, err := tracing.InitTracer(cfg.JaegerEndpoint, "api")
	if err != nil {
		logrus.Fatalf("Failed to initialize tracer: %v", err)
	}
	defer tp.Shutdown(context.Background())

	tracer := otel.Tracer("api")

	// Initialize database
	db, err := database.NewDB(cfg)
	if err != nil {
		logrus.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Initialize Redis
	redisClient, err := redis.NewClient(cfg)
	if err != nil {
		logrus.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer redisClient.Close()

	// Initialize GraphQL resolver
	resolver := graph.NewResolver(db, redisClient)

	// Create GraphQL server
	srv := handler.NewDefaultServer(graph.NewExecutableSchema(graph.Config{Resolvers: resolver}))

	// Setup Gin router
	router := gin.Default()

	// CORS middleware
	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:3001"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	// Health check endpoint
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	// GraphQL playground
	router.GET("/", playground.Handler("GraphQL playground", "/query"))

	// GraphQL endpoint
	router.POST("/query", gin.WrapH(srv))

	// REST endpoints for additional functionality
	api := router.Group("/api/v1")
	{
		api.GET("/pending", getPendingTransactions(db, redisClient, tracer))
		api.GET("/gas", getGasStats(db, redisClient, tracer))
		api.GET("/inclusion/:hash", getInclusion(db, tracer))
		api.GET("/metrics", getMetrics(redisClient, tracer))
	}

	// Start server
	server := &http.Server{
		Addr:    ":8080",
		Handler: router,
	}

	go func() {
		logrus.Info("Starting API server on :8080")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logrus.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logrus.Info("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logrus.Fatalf("Server forced to shutdown: %v", err)
	}

	logrus.Info("Server exited")
}

func getPendingTransactions(db *database.DB, redis *redis.Client, tracer trace.Tracer) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, span := tracer.Start(c.Request.Context(), "getPendingTransactions")
		defer span.End()

		// Try cache first
		if cached, err := redis.GetCachedPendingTxs(ctx); err == nil && cached != nil {
			c.JSON(http.StatusOK, gin.H{"data": cached})
			return
		}

		// Get from database
		limit := 100
		if limitStr := c.Query("limit"); limitStr != "" {
			if l, err := strconv.Atoi(limitStr); err == nil {
				limit = l
			}
		}

		var minValue *string
		if minValueStr := c.Query("minValue"); minValueStr != "" {
			minValue = &minValueStr
		}

		var toAddr *string
		if toAddrStr := c.Query("to"); toAddrStr != "" {
			toAddr = &toAddrStr
		}

		txs, err := db.GetPendingTxs(limit, minValue, toAddr)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		// Cache the result
		redis.CachePendingTxs(ctx, txs, 2*time.Second)

		c.JSON(http.StatusOK, gin.H{"data": txs})
	}
}

func getGasStats(db *database.DB, redis *redis.Client, tracer trace.Tracer) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, span := tracer.Start(c.Request.Context(), "getGasStats")
		defer span.End()

		// Try cache first
		if cached, err := redis.GetCachedGasStats(ctx); err == nil && cached != nil {
			c.JSON(http.StatusOK, gin.H{"data": cached})
			return
		}

		// Get from database
		stats, err := db.GetLatestGasStats()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		if stats != nil {
			// Cache the result
			redis.CacheGasStats(ctx, stats, 2*time.Second)
		}

		c.JSON(http.StatusOK, gin.H{"data": stats})
	}
}

func getInclusion(db *database.DB, tracer trace.Tracer) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, span := tracer.Start(c.Request.Context(), "getInclusion")
		defer span.End()

		hash := c.Param("hash")
		inclusion, err := db.GetInclusion(hash)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		if inclusion == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "inclusion not found"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"data": inclusion})
	}
}

func getMetrics(redis *redis.Client, tracer trace.Tracer) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, span := tracer.Start(c.Request.Context(), "getMetrics")
		defer span.End()

		metrics := make(map[string]int64)

		// Get various counters from Redis
		counters := []string{
			"pending_tx_received",
			"pending_tx_processed",
			"pending_tx_dropped",
		}

		for _, counter := range counters {
			if value, err := redis.GetCounter(ctx, counter); err == nil {
				metrics[counter] = value
			}
		}

		c.JSON(http.StatusOK, gin.H{"data": metrics})
	}
}
