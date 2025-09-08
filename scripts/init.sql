-- Database initialization script for Mempool Explorer

CREATE TABLE IF NOT EXISTS pending_tx (
    hash TEXT PRIMARY KEY,
    from_addr TEXT NOT NULL,
    to_addr TEXT,
    value NUMERIC(78,0) NOT NULL,
    gas BIGINT NOT NULL,
    max_fee_per_gas BIGINT,
    max_priority_fee_per_gas BIGINT,
    nonce BIGINT NOT NULL,
    first_seen TIMESTAMP NOT NULL,
    last_seen TIMESTAMP NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','included','dropped'))
);

CREATE TABLE IF NOT EXISTS inclusion (
    hash TEXT PRIMARY KEY,
    block_number BIGINT NOT NULL,
    inclusion_ts TIMESTAMP NOT NULL,
    inclusion_delay_ms BIGINT NOT NULL,
    FOREIGN KEY(hash) REFERENCES pending_tx(hash)
);

CREATE TABLE IF NOT EXISTS gas_stats (
    ts TIMESTAMP PRIMARY KEY,
    base_fee BIGINT NOT NULL,
    p50_tip BIGINT NOT NULL,
    p90_tip BIGINT NOT NULL
);

-- Indexes for performance
CREATE INDEX IF NOT EXISTS idx_pending_tx_status ON pending_tx(status);
CREATE INDEX IF NOT EXISTS idx_pending_tx_first_seen ON pending_tx(first_seen);
CREATE INDEX IF NOT EXISTS idx_pending_tx_value ON pending_tx(value);
CREATE INDEX IF NOT EXISTS idx_pending_tx_from_addr ON pending_tx(from_addr);
CREATE INDEX IF NOT EXISTS idx_pending_tx_to_addr ON pending_tx(to_addr);
CREATE INDEX IF NOT EXISTS idx_inclusion_block_number ON inclusion(block_number);
CREATE INDEX IF NOT EXISTS idx_gas_stats_ts ON gas_stats(ts);

-- Create a function to clean up old data (optional)
CREATE OR REPLACE FUNCTION cleanup_old_data()
RETURNS void AS $$
BEGIN
    -- Remove pending transactions older than 1 hour that are still pending
    DELETE FROM pending_tx 
    WHERE status = 'pending' 
    AND first_seen < NOW() - INTERVAL '1 hour';
    
    -- Remove gas stats older than 24 hours
    DELETE FROM gas_stats 
    WHERE ts < NOW() - INTERVAL '24 hours';
END;
$$ LANGUAGE plpgsql;
