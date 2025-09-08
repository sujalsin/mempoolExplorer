package models

import (
	"time"
)

// PendingTx represents a pending transaction in the mempool
type PendingTx struct {
	Hash                 string    `json:"hash" db:"hash"`
	FromAddr             string    `json:"fromAddr" db:"from_addr"`
	ToAddr               *string   `json:"toAddr" db:"to_addr"`
	Value                string    `json:"value" db:"value"`
	Gas                  uint64    `json:"gas" db:"gas"`
	MaxFeePerGas         *uint64   `json:"maxFeePerGas" db:"max_fee_per_gas"`
	MaxPriorityFeePerGas *uint64   `json:"maxPriorityFeePerGas" db:"max_priority_fee_per_gas"`
	Nonce                uint64    `json:"nonce" db:"nonce"`
	FirstSeen            time.Time `json:"firstSeen" db:"first_seen"`
	LastSeen             time.Time `json:"lastSeen" db:"last_seen"`
	Status               string    `json:"status" db:"status"`
}

// Inclusion represents transaction inclusion details
type Inclusion struct {
	Hash             string    `json:"hash" db:"hash"`
	BlockNumber      uint64    `json:"blockNumber" db:"block_number"`
	InclusionTs      time.Time `json:"inclusionTs" db:"inclusion_ts"`
	InclusionDelayMs int64     `json:"inclusionDelayMs" db:"inclusion_delay_ms"`
}

// GasStats represents gas fee statistics at a point in time
type GasStats struct {
	Ts      time.Time `json:"ts" db:"ts"`
	BaseFee uint64    `json:"baseFee" db:"base_fee"`
	P50Tip  uint64    `json:"p50Tip" db:"p50_tip"`
	P90Tip  uint64    `json:"p90Tip" db:"p90_tip"`
}

// TransactionStatus represents the possible states of a transaction
type TransactionStatus string

const (
	StatusPending  TransactionStatus = "pending"
	StatusIncluded TransactionStatus = "included"
	StatusDropped  TransactionStatus = "dropped"
)

// WebSocketMessage represents a message from the Ethereum node
type WebSocketMessage struct {
	Jsonrpc string      `json:"jsonrpc"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params"`
	ID      interface{} `json:"id,omitempty"`
}

// PendingTransactionParams represents the params for newPendingTransactions
type PendingTransactionParams struct {
	Result string `json:"result"`
}

// NewHeadParams represents the params for newHeads
type NewHeadParams struct {
	Result struct {
		Number string `json:"number"`
		Hash   string `json:"hash"`
	} `json:"result"`
}

// TransactionDetails represents detailed transaction information from eth_getTransactionByHash
type TransactionDetails struct {
	Hash                 string `json:"hash"`
	From                 string `json:"from"`
	To                   string `json:"to"`
	Value                string `json:"value"`
	Gas                  string `json:"gas"`
	GasPrice             string `json:"gasPrice"`
	MaxFeePerGas         string `json:"maxFeePerGas"`
	MaxPriorityFeePerGas string `json:"maxPriorityFeePerGas"`
	Nonce                string `json:"nonce"`
	BlockNumber          string `json:"blockNumber"`
	BlockHash            string `json:"blockHash"`
	TransactionIndex     string `json:"transactionIndex"`
}
