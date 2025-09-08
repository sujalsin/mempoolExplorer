package database

import (
	"mempool-explorer/internal/config"
	"mempool-explorer/internal/models"
	"testing"
	"time"
)

func TestDatabase(t *testing.T) {
	// This is a basic test - in a real scenario you'd use a test database
	cfg := &config.Config{
		DBHost:     "localhost",
		DBPort:     "5433",
		DBName:     "mempool_explorer_test",
		DBUser:     "postgres",
		DBPassword: "password",
	}

	db, err := NewDB(cfg)
	if err != nil {
		t.Skipf("Skipping database test - could not connect: %v", err)
	}
	defer db.Close()

	// Test inserting a pending transaction
	tx := &models.PendingTx{
		Hash:                 "0x1234567890abcdef",
		FromAddr:             "0xabcdef1234567890",
		ToAddr:               stringPtr("0x9876543210fedcba"),
		Value:                "1000000000000000000", // 1 ETH in wei
		Gas:                  21000,
		MaxFeePerGas:         uint64Ptr(20000000000), // 20 gwei
		MaxPriorityFeePerGas: uint64Ptr(2000000000),  // 2 gwei
		Nonce:                1,
		FirstSeen:            time.Now(),
		LastSeen:             time.Now(),
		Status:               string(models.StatusPending),
	}

	err = db.UpsertPendingTx(tx)
	if err != nil {
		t.Fatalf("Failed to insert pending transaction: %v", err)
	}

	// Test retrieving pending transactions
	txs, err := db.GetPendingTxs(10, nil, nil)
	if err != nil {
		t.Fatalf("Failed to get pending transactions: %v", err)
	}

	if len(txs) == 0 {
		t.Fatal("Expected at least one pending transaction")
	}

	// Test updating transaction status
	err = db.UpdateTxStatus(tx.Hash, string(models.StatusIncluded))
	if err != nil {
		t.Fatalf("Failed to update transaction status: %v", err)
	}

	// Test inserting inclusion details
	inclusion := &models.Inclusion{
		Hash:             tx.Hash,
		BlockNumber:      12345,
		InclusionTs:      time.Now(),
		InclusionDelayMs: 5000,
	}

	err = db.InsertInclusion(inclusion)
	if err != nil {
		t.Fatalf("Failed to insert inclusion: %v", err)
	}

	// Test retrieving inclusion
	retrievedInclusion, err := db.GetInclusion(tx.Hash)
	if err != nil {
		t.Fatalf("Failed to get inclusion: %v", err)
	}

	if retrievedInclusion == nil {
		t.Fatal("Expected inclusion to be found")
	}

	if retrievedInclusion.BlockNumber != inclusion.BlockNumber {
		t.Fatalf("Expected block number %d, got %d", inclusion.BlockNumber, retrievedInclusion.BlockNumber)
	}
}

func stringPtr(s string) *string {
	return &s
}

func uint64Ptr(u uint64) *uint64 {
	return &u
}
