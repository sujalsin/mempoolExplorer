# Ethereum Mempool Explorer

A real-time dashboard that monitors the Ethereum mempool to provide insights before transactions are confirmed on the blockchain. This project demonstrates real-time data ingestion, WebSocket streaming, ETL processes, and modern observability practices.

## 🏗️ Architecture

```
Anvil(WS) ─> Ingestor(Go) ─> PostgreSQL + Redis
           └> Inclusion Watcher(Go)
API(Go: REST/GraphQL) ─> React UI
```

## ✨ Features

- **Real-time Mempool Monitoring**: Stream pending transactions from Ethereum mempool via WebSocket
- **Gas Analytics**: Track gas fees and estimate inclusion costs with percentile calculations
- **Inclusion Tracking**: Monitor transaction inclusion latency and success rates
- **Live Dashboard**: React-based UI with real-time updates and filtering
- **Observability**: OpenTelemetry tracing, metrics, and distributed tracing with Jaeger
- **Resilience**: Circuit breakers, backpressure handling, rate limiting, and auto-reconnection
- **Caching**: Redis-based caching for high-performance data access
- **GraphQL API**: Modern API with subscriptions for real-time updates

## 🛠️ Tech Stack

- **Backend**: Go (Gin, GraphQL with gqlgen, WebSocket client)
- **Frontend**: React with TypeScript, Apollo Client
- **Database**: PostgreSQL with optimized indexes
- **Cache**: Redis for high-performance caching
- **Monitoring**: Jaeger (OpenTelemetry) for distributed tracing
- **Containerization**: Docker & Docker Compose
- **Ethereum Node**: Anvil (local development)

## 🚀 Quick Start

### Prerequisites

- Docker and Docker Compose
- Node.js 18+ (for seeding transactions)
- Anvil (Foundry) for local Ethereum node

### 1. Start the Ethereum Node

```bash
# Install Foundry if you haven't already
curl -L https://foundry.paradigm.xyz | bash
foundryup

# Start Anvil with 5-second block time to allow mempool formation
anvil --block-time 5
```

### 2. Start All Services

```bash
# Clone and navigate to the project
cd mempoolExplorer

# Start all services
make up

# Or use docker-compose directly
docker-compose up -d
```

### 3. Seed the Mempool (Optional)

```bash
# Install dependencies for seeding script
cd scripts
npm install ethers

# Seed with test transactions
make seed
# Or: node seed-transactions.js
```

### 4. Access the Application

- **Frontend Dashboard**: http://localhost:3001
- **GraphQL Playground**: http://localhost:8081
- **REST API**: http://localhost:8081/api/v1/
- **Jaeger UI**: http://localhost:16687

## 📊 Services Overview

### Ingestor Service (`cmd/ingestor/`)
- Connects to Ethereum node via WebSocket
- Subscribes to `newPendingTransactions` events
- Fetches transaction details with rate limiting
- Implements circuit breaker for resilience
- Publishes updates to Redis for real-time notifications

### Watcher Service (`cmd/watcher/`)
- Monitors new blocks via `newHeads` subscription
- Tracks transaction inclusion and calculates latency
- Cleans up old pending transactions
- Updates transaction status in database

### API Service (`cmd/api/`)
- Serves GraphQL API with subscriptions
- Provides REST endpoints for additional functionality
- Implements caching with Redis
- Includes health checks and metrics endpoints

### Web Frontend (`web/`)
- React-based dashboard with real-time updates
- Apollo Client for GraphQL integration
- Responsive design with modern UI
- Real-time transaction table with filtering

## 🗄️ Database Schema

```sql
-- Pending transactions table
CREATE TABLE pending_tx (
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

-- Transaction inclusion tracking
CREATE TABLE inclusion (
    hash TEXT PRIMARY KEY,
    block_number BIGINT NOT NULL,
    inclusion_ts TIMESTAMP NOT NULL,
    inclusion_delay_ms BIGINT NOT NULL,
    FOREIGN KEY(hash) REFERENCES pending_tx(hash)
);

-- Gas statistics time series
CREATE TABLE gas_stats (
    ts TIMESTAMP PRIMARY KEY,
    base_fee BIGINT NOT NULL,
    p50_tip BIGINT NOT NULL,
    p90_tip BIGINT NOT NULL
);
```

## 🔧 Development

### Available Commands

```bash
make help              # Show all available commands
make build             # Build all services
make up                # Start all services
make down              # Stop all services
make logs              # Show logs for all services
make logs-api          # Show logs for API service
make logs-ingestor     # Show logs for ingestor service
make logs-watcher      # Show logs for watcher service
make clean             # Clean up containers and volumes
make test              # Run tests
make seed              # Seed mempool with test transactions
make generate-graphql  # Generate GraphQL code
make dev-setup         # Show development setup instructions
make status            # Show status of all services
```

### Development Setup

1. **Start Anvil**: `anvil --block-time 5`
2. **Start Services**: `make up`
3. **Seed Transactions**: `make seed`
4. **Open Dashboard**: http://localhost:3001

### Project Structure

```
mempoolExplorer/
├── cmd/
│   ├── api/           # GraphQL/REST API service
│   ├── ingestor/      # Transaction ingestion service
│   └── watcher/       # Block inclusion watcher
├── internal/
│   ├── config/        # Configuration management
│   ├── database/      # Database layer
│   ├── models/        # Data models
│   ├── redis/         # Redis client
│   └── tracing/       # OpenTelemetry setup
├── web/               # React frontend
├── scripts/           # Utility scripts
└── docker-compose.yml # Service orchestration
```

## 📈 Monitoring & Observability

### Jaeger Tracing
- Distributed tracing across all services
- Performance monitoring and bottleneck identification
- Request flow visualization

### Metrics
- Transaction processing rates
- Error rates and circuit breaker status
- Database and Redis performance
- Gas fee statistics

### Health Checks
- All services include health check endpoints
- Docker health checks for container orchestration
- Database and Redis connectivity monitoring

## 🧪 Testing

```bash
# Run unit tests
make test

# Run integration tests (requires running services)
go test ./... -tags=integration

# Performance testing
go test ./... -bench=.
```

## 🚀 Production Considerations

### Scaling
- Horizontal scaling of ingestor services
- Database read replicas for API service
- Redis clustering for high availability

### Security
- API rate limiting and authentication
- Database connection encryption
- Secure WebSocket connections

### Monitoring
- Prometheus metrics collection
- Grafana dashboards
- Alerting for service health

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests
5. Submit a pull request

## 📄 License

This project is licensed under the MIT License - see the LICENSE file for details.

## 🙏 Acknowledgments

- Built for the Crypto Data Foundation role requirements
- Demonstrates real-time data processing and blockchain integration
- Showcases modern Go and React development practices
