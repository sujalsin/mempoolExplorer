package database

import (
	"database/sql"
	"fmt"
	"mempool-explorer/internal/config"
	"mempool-explorer/internal/models"

	_ "github.com/lib/pq"
	"github.com/sirupsen/logrus"
)

type DB struct {
	conn *sql.DB
}

// Conn returns the underlying database connection
func (db *DB) Conn() *sql.DB {
	return db.conn
}

// NewDB creates a new database connection
func NewDB(cfg *config.Config) (*DB, error) {
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName)

	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	logrus.Info("Successfully connected to database")
	return &DB{conn: conn}, nil
}

// Close closes the database connection
func (db *DB) Close() error {
	return db.conn.Close()
}

// UpsertPendingTx inserts or updates a pending transaction
func (db *DB) UpsertPendingTx(tx *models.PendingTx) error {
	query := `
		INSERT INTO pending_tx (hash, from_addr, to_addr, value, gas, max_fee_per_gas, 
		                       max_priority_fee_per_gas, nonce, first_seen, last_seen, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (hash) DO UPDATE SET
			last_seen = EXCLUDED.last_seen,
			status = EXCLUDED.status
	`

	_, err := db.conn.Exec(query, tx.Hash, tx.FromAddr, tx.ToAddr, tx.Value, tx.Gas,
		tx.MaxFeePerGas, tx.MaxPriorityFeePerGas, tx.Nonce, tx.FirstSeen, tx.LastSeen, tx.Status)
	return err
}

// GetPendingTxs retrieves pending transactions with optional filters
func (db *DB) GetPendingTxs(limit int, minValue *string, toAddr *string) ([]*models.PendingTx, error) {
	query := `
		SELECT hash, from_addr, to_addr, value, gas, max_fee_per_gas, 
		       max_priority_fee_per_gas, nonce, first_seen, last_seen, status
		FROM pending_tx
		WHERE status = 'pending'
	`
	args := []interface{}{}
	argIndex := 1

	if minValue != nil {
		query += fmt.Sprintf(" AND value >= $%d", argIndex)
		args = append(args, *minValue)
		argIndex++
	}

	if toAddr != nil {
		query += fmt.Sprintf(" AND to_addr = $%d", argIndex)
		args = append(args, *toAddr)
		argIndex++
	}

	query += " ORDER BY first_seen DESC LIMIT $" + fmt.Sprintf("%d", argIndex)
	args = append(args, limit)

	rows, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var txs []*models.PendingTx
	for rows.Next() {
		tx := &models.PendingTx{}
		err := rows.Scan(&tx.Hash, &tx.FromAddr, &tx.ToAddr, &tx.Value, &tx.Gas,
			&tx.MaxFeePerGas, &tx.MaxPriorityFeePerGas, &tx.Nonce,
			&tx.FirstSeen, &tx.LastSeen, &tx.Status)
		if err != nil {
			return nil, err
		}
		txs = append(txs, tx)
	}

	return txs, nil
}

// UpdateTxStatus updates the status of a transaction
func (db *DB) UpdateTxStatus(hash string, status string) error {
	query := "UPDATE pending_tx SET status = $1 WHERE hash = $2"
	_, err := db.conn.Exec(query, status, hash)
	return err
}

// InsertInclusion inserts inclusion details for a transaction
func (db *DB) InsertInclusion(inclusion *models.Inclusion) error {
	query := `
		INSERT INTO inclusion (hash, block_number, inclusion_ts, inclusion_delay_ms)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (hash) DO NOTHING
	`
	_, err := db.conn.Exec(query, inclusion.Hash, inclusion.BlockNumber,
		inclusion.InclusionTs, inclusion.InclusionDelayMs)
	return err
}

// GetInclusion retrieves inclusion details for a transaction
func (db *DB) GetInclusion(hash string) (*models.Inclusion, error) {
	query := `
		SELECT hash, block_number, inclusion_ts, inclusion_delay_ms
		FROM inclusion
		WHERE hash = $1
	`

	inclusion := &models.Inclusion{}
	err := db.conn.QueryRow(query, hash).Scan(
		&inclusion.Hash, &inclusion.BlockNumber,
		&inclusion.InclusionTs, &inclusion.InclusionDelayMs)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return inclusion, nil
}

// InsertGasStats inserts gas statistics
func (db *DB) InsertGasStats(stats *models.GasStats) error {
	query := `
		INSERT INTO gas_stats (ts, base_fee, p50_tip, p90_tip)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (ts) DO UPDATE SET
			base_fee = EXCLUDED.base_fee,
			p50_tip = EXCLUDED.p50_tip,
			p90_tip = EXCLUDED.p90_tip
	`
	_, err := db.conn.Exec(query, stats.Ts, stats.BaseFee, stats.P50Tip, stats.P90Tip)
	return err
}

// GetLatestGasStats retrieves the latest gas statistics
func (db *DB) GetLatestGasStats() (*models.GasStats, error) {
	query := `
		SELECT ts, base_fee, p50_tip, p90_tip
		FROM gas_stats
		ORDER BY ts DESC
		LIMIT 1
	`

	stats := &models.GasStats{}
	err := db.conn.QueryRow(query).Scan(&stats.Ts, &stats.BaseFee, &stats.P50Tip, &stats.P90Tip)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return stats, nil
}
