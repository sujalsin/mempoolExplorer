package main

import (
	"context"
	"mempool-explorer/internal/config"
	"mempool-explorer/internal/database"
	"mempool-explorer/internal/models"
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

type Watcher struct {
	cfg       *config.Config
	db        *database.DB
	ethClient *ethclient.Client
	wsConn    *websocket.Conn
	breaker   *gobreaker.CircuitBreaker
	tracer    trace.Tracer
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func main() {
	cfg := config.LoadConfig()

	// Initialize tracing
	tp, err := tracing.InitTracer(cfg.JaegerEndpoint, "watcher")
	if err != nil {
		logrus.Fatalf("Failed to initialize tracer: %v", err)
	}
	defer tp.Shutdown(context.Background())

	tracer := otel.Tracer("watcher")

	// Initialize database
	db, err := database.NewDB(cfg)
	if err != nil {
		logrus.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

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

	watcher := &Watcher{
		cfg:       cfg,
		db:        db,
		ethClient: ethClient,
		breaker:   breaker,
		tracer:    tracer,
		ctx:       ctx,
		cancel:    cancel,
	}

	// Start WebSocket connection for new blocks
	go watcher.connectWebSocket()

	// Start cleanup routine for old pending transactions
	go watcher.cleanupOldTransactions()

	// Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logrus.Info("Shutting down watcher...")
	cancel()
	watcher.wg.Wait()
}

func (w *Watcher) connectWebSocket() {
	w.wg.Add(1)
	defer w.wg.Done()

	for {
		select {
		case <-w.ctx.Done():
			return
		default:
			if err := w.breaker.Execute(func() (interface{}, error) {
				return w.connectAndListen()
			}); err != nil {
				logrus.Errorf("WebSocket connection failed: %v", err)
				time.Sleep(5 * time.Second)
				continue
			}
		}
	}
}

func (w *Watcher) connectAndListen() (interface{}, error) {
	u, err := url.Parse(w.cfg.WSURL)
	if err != nil {
		return nil, err
	}

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	w.wsConn = conn
	logrus.Info("Connected to Ethereum WebSocket for block watching")

	// Subscribe to new blocks
	subscribeMsg := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "eth_subscribe",
		"params":  []string{"newHeads"},
		"id":      1,
	}

	if err := conn.WriteJSON(subscribeMsg); err != nil {
		return nil, err
	}

	// Read messages
	for {
		select {
		case <-w.ctx.Done():
			return nil, nil
		default:
			var msg models.WebSocketMessage
			if err := conn.ReadJSON(&msg); err != nil {
				return nil, err
			}

			if msg.Method == "eth_subscription" {
				w.handleNewBlock(msg)
			}
		}
	}
}

func (w *Watcher) handleNewBlock(msg models.WebSocketMessage) {
	ctx, span := w.tracer.Start(w.ctx, "handleNewBlock")
	defer span.End()

	params, ok := msg.Params.(map[string]interface{})
	if !ok {
		return
	}

	result, ok := params["result"].(map[string]interface{})
	if !ok {
		return
	}

	blockNumber, ok := result["number"].(string)
	if !ok {
		return
	}

	blockHash, ok := result["hash"].(string)
	if !ok {
		return
	}

	logrus.Infof("New block: %s (number: %s)", blockHash, blockNumber)

	// Process the block to check for included transactions
	go w.processBlock(ctx, blockNumber, blockHash)
}

func (w *Watcher) processBlock(ctx context.Context, blockNumberStr, blockHash string) {
	ctx, span := w.tracer.Start(ctx, "processBlock")
	defer span.End()

	// Parse block number
	blockNumber := common.HexToHash(blockNumberStr).Big()

	// Get block details
	block, err := w.ethClient.BlockByHash(ctx, common.HexToHash(blockHash))
	if err != nil {
		logrus.Errorf("Failed to get block %s: %v", blockHash, err)
		return
	}

	// Get all pending transactions from database
	pendingTxs, err := w.db.GetPendingTxs(10000, nil, nil)
	if err != nil {
		logrus.Errorf("Failed to get pending transactions: %v", err)
		return
	}

	// Create a map of pending transaction hashes for quick lookup
	pendingTxMap := make(map[string]*models.PendingTx)
	for _, tx := range pendingTxs {
		pendingTxMap[tx.Hash] = tx
	}

	// Check which transactions were included in this block
	includedCount := 0
	for _, tx := range block.Transactions() {
		txHash := tx.Hash().Hex()
		if pendingTx, exists := pendingTxMap[txHash]; exists {
			// Transaction was included
			inclusion := &models.Inclusion{
				Hash:             txHash,
				BlockNumber:      block.NumberU64(),
				InclusionTs:      time.Now(),
				InclusionDelayMs: time.Since(pendingTx.FirstSeen).Milliseconds(),
			}

			// Store inclusion details
			if err := w.db.InsertInclusion(inclusion); err != nil {
				logrus.Errorf("Failed to store inclusion for tx %s: %v", txHash, err)
				continue
			}

			// Update transaction status
			if err := w.db.UpdateTxStatus(txHash, string(models.StatusIncluded)); err != nil {
				logrus.Errorf("Failed to update status for tx %s: %v", txHash, err)
				continue
			}

			includedCount++
			logrus.Debugf("Transaction %s included in block %d", txHash, block.NumberU64())
		}
	}

	if includedCount > 0 {
		logrus.Infof("Block %d included %d pending transactions", block.NumberU64(), includedCount)
	}
}

func (w *Watcher) cleanupOldTransactions() {
	w.wg.Add(1)
	defer w.wg.Done()

	ticker := time.NewTicker(1 * time.Hour) // Run every hour
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.performCleanup()
		}
	}
}

func (w *Watcher) performCleanup() {
	ctx, span := w.tracer.Start(w.ctx, "performCleanup")
	defer span.End()

	// Mark old pending transactions as dropped
	// This is a simplified approach - in production you might want more sophisticated logic
	query := `
		UPDATE pending_tx 
		SET status = 'dropped' 
		WHERE status = 'pending' 
		AND first_seen < NOW() - INTERVAL '1 hour'
	`

	_, err := w.db.Conn().Exec(query)
	if err != nil {
		logrus.Errorf("Failed to cleanup old transactions: %v", err)
		return
	}

	logrus.Info("Cleaned up old pending transactions")
}
