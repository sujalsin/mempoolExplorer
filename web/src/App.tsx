import { ApolloClient, ApolloProvider, gql, InMemoryCache, useQuery, useSubscription } from '@apollo/client';
import { formatDistanceToNow } from 'date-fns';
import React, { useEffect, useState } from 'react';
import './App.css';

const API_URL = process.env.REACT_APP_API_URL || 'http://localhost:8081';

const client = new ApolloClient({
  uri: `${API_URL}/query`,
  cache: new InMemoryCache(),
});

const GET_PENDING_TRANSACTIONS = gql`
  query GetPendingTransactions($limit: Int, $minValue: String, $to: String) {
    pending(limit: $limit, minValue: $minValue, to: $to) {
      hash
      fromAddr
      toAddr
      value
      gas
      maxFeePerGas
      maxPriorityFeePerGas
      nonce
      firstSeen
      lastSeen
      status
    }
  }
`;

const GET_GAS_STATS = gql`
  query GetGasStats {
    gas {
      ts
      baseFee
      p50Tip
      p90Tip
    }
  }
`;

const PENDING_TX_SUBSCRIPTION = gql`
  subscription PendingTxUpdates {
    pendingTxUpdates {
      hash
      fromAddr
      toAddr
      value
      gas
      maxFeePerGas
      maxPriorityFeePerGas
      nonce
      firstSeen
      lastSeen
      status
    }
  }
`;

interface PendingTx {
  hash: string;
  fromAddr: string;
  toAddr?: string;
  value: string;
  gas: number;
  maxFeePerGas?: number;
  maxPriorityFeePerGas?: number;
  nonce: number;
  firstSeen: string;
  lastSeen: string;
  status: string;
}

interface GasStats {
  ts: string;
  baseFee: string;
  p50Tip: string;
  p90Tip: string;
}

interface Metrics {
  pending_tx_received: number;
  pending_tx_processed: number;
  pending_tx_dropped: number;
}

function Dashboard() {
  const [filters, setFilters] = useState({
    limit: 100,
    minValue: '',
    to: ''
  });
  const [metrics, setMetrics] = useState<Metrics | null>(null);

  const { data: pendingData, loading: pendingLoading, error: pendingError, refetch: refetchPending } = useQuery(
    GET_PENDING_TRANSACTIONS,
    {
      variables: filters,
      pollInterval: 5000,
    }
  );

  const { data: gasData, loading: gasLoading, error: gasError } = useQuery(
    GET_GAS_STATS,
    {
      pollInterval: 10000,
    }
  );

  const { data: subscriptionData } = useSubscription(PENDING_TX_SUBSCRIPTION);

  // Fetch metrics
  useEffect(() => {
    const fetchMetrics = async () => {
      try {
        const response = await fetch(`${API_URL}/api/v1/metrics`);
        const data = await response.json();
        setMetrics(data.data);
      } catch (error) {
        console.error('Failed to fetch metrics:', error);
      }
    };

    fetchMetrics();
    const interval = setInterval(fetchMetrics, 10000);
    return () => clearInterval(interval);
  }, []);

  const handleFilterChange = (key: string, value: string) => {
    setFilters(prev => ({
      ...prev,
      [key]: value
    }));
  };

  const formatValue = (value: string) => {
    const wei = BigInt(value);
    const eth = Number(wei) / 1e18;
    return `${eth.toFixed(4)} ETH`;
  };

  const formatGasPrice = (gasPrice?: number) => {
    if (!gasPrice) return 'N/A';
    return `${(gasPrice / 1e9).toFixed(2)} Gwei`;
  };

  const formatAddress = (address: string) => {
    return `${address.slice(0, 6)}...${address.slice(-4)}`;
  };

  const pendingTxs = pendingData?.pending || [];

  return (
    <div className="container">
      <header className="header">
        <h1>Ethereum Mempool Explorer</h1>
        <p>Real-time monitoring of pending transactions</p>
      </header>

      {/* Metrics */}
      {metrics && (
        <div className="stats-grid">
          <div className="stat-card">
            <div className="stat-value">{metrics.pending_tx_received.toLocaleString()}</div>
            <div className="stat-label">Transactions Received</div>
          </div>
          <div className="stat-card">
            <div className="stat-value">{metrics.pending_tx_processed.toLocaleString()}</div>
            <div className="stat-label">Transactions Processed</div>
          </div>
          <div className="stat-card">
            <div className="stat-value">{metrics.pending_tx_dropped.toLocaleString()}</div>
            <div className="stat-label">Transactions Dropped</div>
          </div>
          <div className="stat-card">
            <div className="stat-value">{pendingTxs.length}</div>
            <div className="stat-label">Currently Pending</div>
          </div>
        </div>
      )}

      {/* Gas Stats */}
      {gasData?.gas && (
        <div className="card">
          <h2>Gas Statistics</h2>
          <div className="stats-grid">
            <div className="stat-card">
              <div className="stat-value">{formatGasPrice(parseInt(gasData.gas.baseFee))}</div>
              <div className="stat-label">Base Fee</div>
            </div>
            <div className="stat-card">
              <div className="stat-value">{formatGasPrice(parseInt(gasData.gas.p50Tip))}</div>
              <div className="stat-label">P50 Tip</div>
            </div>
            <div className="stat-card">
              <div className="stat-value">{formatGasPrice(parseInt(gasData.gas.p90Tip))}</div>
              <div className="stat-label">P90 Tip</div>
            </div>
          </div>
        </div>
      )}

      {/* Filters */}
      <div className="card">
        <h2>Filters</h2>
        <div className="filters">
          <input
            type="number"
            placeholder="Limit"
            value={filters.limit}
            onChange={(e) => handleFilterChange('limit', e.target.value)}
            className="filter-input"
          />
          <input
            type="text"
            placeholder="Minimum Value (Wei)"
            value={filters.minValue}
            onChange={(e) => handleFilterChange('minValue', e.target.value)}
            className="filter-input"
          />
          <input
            type="text"
            placeholder="To Address"
            value={filters.to}
            onChange={(e) => handleFilterChange('to', e.target.value)}
            className="filter-input"
          />
          <button
            onClick={() => refetchPending()}
            className="refresh-button"
          >
            Refresh
          </button>
        </div>
      </div>

      {/* Pending Transactions */}
      <div className="card">
        <h2>Pending Transactions</h2>
        {pendingLoading && <div className="loading">Loading transactions...</div>}
        {pendingError && <div className="error">Error loading transactions: {pendingError.message}</div>}
        
        {!pendingLoading && !pendingError && (
          <div className="table-container">
            <table>
              <thead>
                <tr>
                  <th>Hash</th>
                  <th>From</th>
                  <th>To</th>
                  <th>Value</th>
                  <th>Gas</th>
                  <th>Max Fee</th>
                  <th>Max Priority Fee</th>
                  <th>Nonce</th>
                  <th>Age</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {pendingTxs.map((tx: PendingTx) => (
                  <tr key={tx.hash}>
                    <td>
                      <span className="address" title={tx.hash}>
                        {formatAddress(tx.hash)}
                      </span>
                    </td>
                    <td>
                      <span className="address" title={tx.fromAddr}>
                        {formatAddress(tx.fromAddr)}
                      </span>
                    </td>
                    <td>
                      {tx.toAddr ? (
                        <span className="address" title={tx.toAddr}>
                          {formatAddress(tx.toAddr)}
                        </span>
                      ) : (
                        <span style={{ color: '#888' }}>Contract Creation</span>
                      )}
                    </td>
                    <td className="value">{formatValue(tx.value)}</td>
                    <td>{tx.gas.toLocaleString()}</td>
                    <td className="gas-info">{formatGasPrice(tx.maxFeePerGas)}</td>
                    <td className="gas-info">{formatGasPrice(tx.maxPriorityFeePerGas)}</td>
                    <td>{tx.nonce}</td>
                    <td>{formatDistanceToNow(new Date(tx.firstSeen), { addSuffix: true })}</td>
                    <td>
                      <span className={`status ${tx.status}`}>
                        {tx.status}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}

function App() {
  return (
    <ApolloProvider client={client}>
      <Dashboard />
    </ApolloProvider>
  );
}

export default App;
