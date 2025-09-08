package main

import (
	"context"
	"mempool-explorer/internal/config"
	"mempool-explorer/internal/database"
	"mempool-explorer/internal/models"
	"mempool-explorer/internal/redis"
	"mempool-explorer/internal/tracing"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
	"github.com/sony/gobreaker"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

type Ingestor struct {
	cfg         *config.Config
	db          *database.DB
	redis       *redis.Client
	wsConn      *websocket.Conn
	ethClient   *ethclient.Client
	breaker     *gobreaker.CircuitBreaker
	tracer      trace.Tracer
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	txChannel   chan string
	rateLimiter chan struct{}
}

func main() {
	cfg := config.LoadConfig()

	// Initialize tracing
	tp, err := tracing.InitTracer(cfg.JaegerEndpoint, "ingestor")
	if err != nil {
		logrus.Fatalf("Failed to initialize tracer: %v", err)
	}
	defer tp.Shutdown(context.Background())

	tracer := otel.Tracer("ingestor")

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

	// Initialize Ethereum client
	ethClient, err := ethclient.Dial(cfg.RPCURL)
	if err != nil {
		logrus.Fatalf("Failed to connect to Ethereum node: %v", err)
	}
	defer ethClient.Close()

	// Initialize circuit breaker
	breaker := gobreaker.NewCircuitBreaker(gobreaker.Settings{
		Name:        "websocket",
		MaxRequests: 3,
		Interval:    time.Minute,
		Timeout:     30 * time.Second,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.ConsecutiveFailures >= uint32(cfg.CircuitBreakerThreshold)
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ingestor := &Ingestor{
		cfg:         cfg,
		db:          db,
		redis:       redisClient,
		ethClient:   ethClient,
		breaker:     breaker,
		tracer:      tracer,
		ctx:         ctx,
		cancel:      cancel,
		txChannel:   make(chan string, cfg.MaxPendingTxs),
		rateLimiter: make(chan struct{}, cfg.RateLimitRPS),
	}

	// Start rate limiter
	go ingestor.startRateLimiter()

	// Start transaction processor
	go ingestor.processTransactions()

	// Start gas stats calculator
	go ingestor.calculateGasStats()

	// Start WebSocket connection
	go ingestor.connectWebSocket()

	// Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logrus.Info("Shutting down ingestor...")
	cancel()
	ingestor.wg.Wait()
}

func (i *Ingestor) connectWebSocket() {
	i.wg.Add(1)
	defer i.wg.Done()

	for {
		select {
		case <-i.ctx.Done():
			return
		default:
			if err := i.breaker.Execute(func() (interface{}, error) {
				return i.connectAndListen()
			}); err != nil {
				logrus.Errorf("WebSocket connection failed: %v", err)
				time.Sleep(5 * time.Second)
				continue
			}
		}
	}
}

func (i *Ingestor) connectAndListen() (interface{}, error) {
	u, err := url.Parse(i.cfg.WSURL)
	if err != nil {
		return nil, err
	}

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	i.wsConn = conn
	logrus.Info("Connected to Ethereum WebSocket")

	// Subscribe to new pending transactions
	subscribeMsg := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "eth_subscribe",
		"params":  []string{"newPendingTransactions"},
		"id":      1,
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return nil, err
	}

	// Read messages
	for {
		select {
		case <-i.ctx.Done():
			return nil, nil
		default:
			var msg models.WebSocketMessage
			if err := conn.ReadJSON(&msg); err != nil {
				return nil, err
			}

			if msg.Method == "eth_subscription" {
				i.handlePendingTransaction(msg)
			}
		}
	}
}

func (i *Ingestor) handlePendingTransaction(msg models.WebSocketMessage) {
	ctx, span := i.tracer.Start(i.ctx, "handlePendingTransaction")
	defer span.End()

	params, ok := msg.Params.(map[string]interface{})
	if !ok {
		return
	}

	result, ok := params["result"].(string)
	if !ok {
		return
	}

	// Send to processing channel
	select {
	case i.txChannel <- result:
		i.redis.IncrementCounter(ctx, "pending_tx_received")
	default:
		// Channel is full, drop the transaction
		i.redis.IncrementCounter(ctx, "pending_tx_dropped")
		logrus.Warn("Transaction channel is full, dropping transaction")
	}
}

func (i *Ingestor) processTransactions() {
	i.wg.Add(1)
	defer i.wg.Done()

	batch := make([]string, 0, i.cfg.BatchSize)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-i.ctx.Done():
			return
		case txHash := <-i.txChannel:
			batch = append(batch, txHash)
			if len(batch) >= i.cfg.BatchSize {
				i.processBatch(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				i.processBatch(batch)
				batch = batch[:0]
			}
		}
	}
}

func (i *Ingestor) processBatch(txHashes []string) {
	ctx, span := i.tracer.Start(i.ctx, "processBatch")
	defer span.End()

	for _, txHash := range txHashes {
		select {
		case <-i.ctx.Done():
			return
		case i.rateLimiter <- struct{}{}:
			go i.fetchAndStoreTransaction(ctx, txHash)
		}
	}
}

func (i *Ingestor) fetchAndStoreTransaction(ctx context.Context, txHash string) {
	defer func() { <-i.rateLimiter }()

	ctx, span := i.tracer.Start(ctx, "fetchAndStoreTransaction")
	defer span.End()

	// Fetch transaction details
	tx, err := i.ethClient.TransactionByHash(ctx, common.HexToHash(txHash))
	if err != nil {
		logrus.Errorf("Failed to fetch transaction %s: %v", txHash, err)
		return
	}

	// Convert to our model
	pendingTx := &models.PendingTx{
		Hash:                 txHash,
		FromAddr:             "", // Will be filled from receipt
		ToAddr:               nil,
		Value:                tx.Value().String(),
		Gas:                  tx.Gas(),
		MaxFeePerGas:         nil,
		MaxPriorityFeePerGas: nil,
		Nonce:                tx.Nonce(),
		FirstSeen:            time.Now(),
		LastSeen:             time.Now(),
		Status:               string(models.StatusPending),
	}

	if tx.To() != nil {
		toAddr := tx.To().Hex()
		pendingTx.ToAddr = &toAddr
	}

	// Handle EIP-1559 transactions
	if tx.Type() == 2 {
		if maxFee := tx.GasFeeCap(); maxFee != nil {
			maxFeeUint := maxFee.Uint64()
			pendingTx.MaxFeePerGas = &maxFeeUint
		}
		if maxPriorityFee := tx.GasTipCap(); maxPriorityFee != nil {
			maxPriorityFeeUint := maxPriorityFee.Uint64()
			pendingTx.MaxPriorityFeePerGas = &maxPriorityFeeUint
		}
	}

	// Get sender address
	msg, err := tx.AsMessage(common.LatestSignerForChainID(tx.ChainId()), nil)
	if err == nil {
		pendingTx.FromAddr = msg.From().Hex()
	}

	// Store in database
	if err := i.db.UpsertPendingTx(pendingTx); err != nil {
		logrus.Errorf("Failed to store transaction %s: %v", txHash, err)
		return
	}

	// Publish to Redis
	if err := i.redis.PublishPendingTx(ctx, pendingTx); err != nil {
		logrus.Errorf("Failed to publish transaction %s: %v", txHash, err)
	}

	i.redis.IncrementCounter(ctx, "pending_tx_processed")
}

func (i *Ingestor) startRateLimiter() {
	ticker := time.NewTicker(time.Second / time.Duration(i.cfg.RateLimitRPS))
	defer ticker.Stop()

	for {
		select {
		case <-i.ctx.Done():
			return
		case <-ticker.C:
			select {
			case i.rateLimiter <- struct{}{}:
			default:
			}
		}
	}
}

func (i *Ingestor) calculateGasStats() {
	i.wg.Add(1)
	defer i.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-i.ctx.Done():
			return
		case <-ticker.C:
			i.updateGasStats()
		}
	}
}

func (i *Ingestor) updateGasStats() {
	ctx, span := i.tracer.Start(i.ctx, "updateGasStats")
	defer span.End()

	// Get latest block
	block, err := i.ethClient.BlockByNumber(ctx, nil)
	if err != nil {
		logrus.Errorf("Failed to get latest block: %v", err)
		return
	}

	baseFee := block.BaseFee().Uint64()

	// Calculate tip percentiles from pending transactions
	// This is a simplified version - in production you'd want more sophisticated calculation
	pendingTxs, err := i.db.GetPendingTxs(1000, nil, nil)
	if err != nil {
		logrus.Errorf("Failed to get pending transactions: %v", err)
		return
	}

	var tips []uint64
	for _, tx := range pendingTxs {
		if tx.MaxPriorityFeePerGas != nil {
			tips = append(tips, *tx.MaxPriorityFeePerGas)
		}
	}

	// Calculate percentiles (simplified)
	p50Tip := uint64(0)
	p90Tip := uint64(0)
	if len(tips) > 0 {
		// Simple percentile calculation - in production use proper percentile calculation
		mid := len(tips) / 2
		p90Index := int(float64(len(tips)) * 0.9)

		if mid < len(tips) {
			p50Tip = tips[mid]
		}
		if p90Index < len(tips) {
			p90Tip = tips[p90Index]
		}
	}

	stats := &models.GasStats{
		Ts:      time.Now(),
		BaseFee: baseFee,
		P50Tip:  p50Tip,
		P90Tip:  p90Tip,
	}

	// Store in database
	if err := i.db.InsertGasStats(stats); err != nil {
		logrus.Errorf("Failed to store gas stats: %v", err)
		return
	}

	// Cache in Redis
	if err := i.redis.CacheGasStats(ctx, stats, 2*time.Second); err != nil {
		logrus.Errorf("Failed to cache gas stats: %v", err)
	}
}
