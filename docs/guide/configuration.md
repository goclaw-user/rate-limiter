# Configuration Reference

Complete configuration options for the Rate Limiter.

## Configuration Methods

The Rate Limiter can be configured via:

1. **Environment Variables** - Runtime configuration
2. **Config File** - YAML/JSON configuration file
3. **Command Line Flags** - Override values
4. **API** - Dynamic configuration via rules API

## Environment Variables

### Core Settings

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `REDIS_URL` | string | - | Redis connection URL (required) |
| `REDIS_PASSWORD` | string | - | Redis password (if required) |
| `REDIS_DB` | int | 0 | Redis database number |
| `REDIS_POOL_SIZE` | int | 100 | Redis connection pool size |
| `REDIS_MAX_RETRIES` | int | 3 | Max connection retry attempts |
| `REDIS_TIMEOUT` | duration | 2s | Redis operation timeout |
| `LISTEN_ADDR` | string | `:8080` | Server listen address |
| `READ_TIMEOUT` | duration | 5s | Read operation timeout |
| `WRITE_TIMEOUT` | duration | 5s | Write operation timeout |
| `IDLE_TIMEOUT` | duration | 60s | Idle connection timeout |

### Rate Limit Defaults

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `DEFAULT_ALGORITHM` | string | `token_bucket` | Default rate limiting algorithm |
| `DEFAULT_LIMIT` | int | 100 | Default requests per window |
| `DEFAULT_WINDOW` | int | 60 | Default window in seconds |
| `DEFAULT_BURST` | int | 10 | Default burst capacity |

### Logging

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `LOG_LEVEL` | string | `info` | Logging level (debug, info, warn, error) |
| `LOG_FORMAT` | string | `json` | Log format (json, text) |
| `LOG_OUTPUT` | string | `stdout` | Log output destination |

### Metrics

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `METRICS_ENABLED` | bool | `true` | Enable Prometheus metrics |
| `METRICS_ADDR` | string | `:9090` | Metrics server address |
| `METRICS_PATH` | string | `/metrics` | Metrics endpoint path |

### Security

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `API_KEY_REQUIRED` | bool | `true` | Require API key authentication |
| `ADMIN_KEY` | string | - | Admin key for privileged operations |
| `TLS_CERT` | string | - | Path to TLS certificate file |
| `TLS_KEY` | string | - | Path to TLS private key file |
| `TLS_MIN_VERSION` | string | `1.2` | Minimum TLS version |

## Configuration File

### YAML Format

Create `config.yaml`:

```yaml
# Server configuration
server:
  listen_addr: :8080
  read_timeout: 5s
  write_timeout: 5s
  idle_timeout: 60s

# Redis configuration
redis:
  url: redis://localhost:6379
  password: ""
  db: 0
  pool_size: 100
  max_retries: 3
  timeout: 2s
  tls_enabled: false

# Default rate limits
defaults:
  algorithm: token_bucket
  limit: 100
  window: 60
  burst: 10

# Logging configuration
logging:
  level: info
  format: json
  output: stdout

# Metrics configuration
metrics:
  enabled: true
  addr: :9090
  path: /metrics

# Security configuration
security:
  api_key_required: true
  admin_key: ""
  tls:
    enabled: false
    cert_file: ""
    key_file: ""
    min_version: "1.2"

# Feature flags
features:
  sliding_window_enabled: true
  leaky_bucket_enabled: true
  custom_keys_enabled: true
  metadata_enabled: true
```

### JSON Format

Create `config.json`:

```json
{
  "server": {
    "listen_addr": ":8080",
    "read_timeout": "5s",
    "write_timeout": "5s",
    "idle_timeout": "60s"
  },
  "redis": {
    "url": "redis://localhost:6379",
    "password": "",
    "db": 0,
    "pool_size": 100,
    "max_retries": 3,
    "timeout": "2s",
    "tls_enabled": false
  },
  "defaults": {
    "algorithm": "token_bucket",
    "limit": 100,
    "window": 60,
    "burst": 10
  },
  "logging": {
    "level": "info",
    "format": "json",
    "output": "stdout"
  },
  "metrics": {
    "enabled": true,
    "addr": ":9090",
    "path": "/metrics"
  }
}
```

## Algorithm Configuration

### Token Bucket

```yaml
algorithm: token_bucket
limit: 100        # Refill rate
burst: 10         # Maximum burst size
window: 60        # Time window for rate calculation
```

**Use Cases**
- APIs that can handle burst traffic
- Need to maintain average rate
- Fair allocation with occasional spikes

### Leaky Bucket

```yaml
algorithm: leaky_bucket
limit: 100        # Bucket capacity
window: 60        # Leak rate (limit/window)
```

**Use Cases**
- Traffic smoothing
- Preventing bursts
- Steady rate enforcement

### Fixed Window

```yaml
algorithm: fixed_window
limit: 100        # Requests per window
window: 60        # Window duration in seconds
```

**Use Cases**
- Simple rate limiting
- Easy to understand
- Can have boundary spikes

### Sliding Window

```yaml
algorithm: sliding_window
limit: 100        # Requests per window
window: 60        # Window duration in seconds
precision: 1      # Slot precision in seconds (default: 1)
```

**Use Cases**
- Precise rate limiting
- No boundary spikes
- Higher memory usage

## Redis Configuration

### Connection Strings

```yaml
# Simple connection
redis:
  url: redis://localhost:6379

# With password
redis:
  url: redis://:password@localhost:6379

# With database
redis:
  url: redis://localhost:6379/1

# Sentinel
redis:
  url: redis-sentinel://sentinel1:26379,sentinel2:26379,master1

# Cluster
redis:
  url: redis-cluster://node1:6379,node2:6379,node3:6379
```

### Advanced Redis Settings

```yaml
redis:
  url: redis://localhost:6379
  pool_size: 100           # Connection pool size
  min_idle_conns: 10       # Minimum idle connections
  max_conn_age: 30m        # Maximum connection age
  idle_timeout: 5m         # Idle connection timeout
  dial_timeout: 5s         # Dial timeout
  read_timeout: 3s         # Read timeout
  write_timeout: 3s        # Write timeout
  max_retries: 3           # Max retry attempts
  min_retry_backoff: 8ms   # Min retry backoff
  max_retry_backoff: 512ms # Max retry backoff
```

## Multi-Tier Configuration

Configure different limits for different tiers:

```yaml
tiers:
  free:
    algorithm: token_bucket
    limit: 100
    burst: 5
    window: 60
  basic:
    algorithm: token_bucket
    limit: 1000
    burst: 50
    window: 60
  pro:
    algorithm: token_bucket
    limit: 10000
    burst: 200
    window: 60
  enterprise:
    algorithm: token_bucket
    limit: 100000
    burst: 1000
    window: 60
```

## Key Generation Patterns

Define how to generate rate limit keys:

```yaml
key_patterns:
  # User-based keys
  user:
    pattern: "user:{user_id}"
    source: header
    header_name: X-User-ID

  # API key-based keys
  api_key:
    pattern: "api:{api_key}"
    source: header
    header_name: X-API-Key

  # IP-based keys
  ip:
    pattern: "ip:{ip_address}"
    source: remote_addr

  # Composite keys
  composite:
    pattern: "{tier}:{user_id}:{endpoint}"
    tier: header:X-Tier
    user_id: header:X-User-ID
    endpoint: path
```

## Dynamic Configuration via API

### Create Rules Programmatically

```bash
# Create a rule
curl -X POST https://api.ratelimiter.com/v1/rules \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "id": "rule-api-v1",
    "name": "API v1 Rate Limit",
    "key_pattern": "api:v1:*",
    "algorithm": "token_bucket",
    "limit": 1000,
    "burst": 50,
    "window": 60,
    "priority": 50,
    "enabled": true
  }'
```

### Update Rules

```bash
curl -X PUT https://api.ratelimiter.com/v1/rules/rule-api-v1 \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "limit": 2000,
    "burst": 100
  }'
```

### Rule Priority

Rules are evaluated in priority order (higher first):

```yaml
rules:
  - id: rule-admin
    priority: 100
    limit: 1000
    key_pattern: "admin:*"

  - id: rule-api-v2
    priority: 80
    limit: 500
    key_pattern: "api:v2:*"

  - id: rule-api-v1
    priority: 50
    limit: 100
    key_pattern: "api:v1:*"

  - id: rule-default
    priority: 0
    limit: 10
    key_pattern: "*"
```

## Environment-Specific Configuration

### Development

```yaml
# config-dev.yaml
redis:
  url: redis://localhost:6379/0

logging:
  level: debug
  format: text

defaults:
  limit: 1000      # More lenient
  window: 60
```

### Production

```yaml
# config-prod.yaml
redis:
  url: redis://redis-cluster.internal:6379/0
  password: ${REDIS_PASSWORD}
  pool_size: 200
  tls_enabled: true

logging:
  level: info
  format: json

defaults:
  limit: 100
  window: 60

security:
  api_key_required: true
  tls:
    enabled: true
    cert_file: /etc/tls/cert.pem
    key_file: /etc/tls/key.pem
```

## Validation

### Configuration Validation

The rate limiter validates configuration on startup:

```bash
# Validate config file
rate-limiter --config config.yaml --validate

# Expected output
✓ Configuration is valid
```

### Common Validation Errors

| Error | Cause | Solution |
|-------|-------|----------|
| `REDIS_URL is required` | Missing Redis URL | Set REDIS_URL environment variable |
| `invalid algorithm: foo` | Unknown algorithm | Use valid algorithm name |
| `limit must be > 0` | Invalid limit value | Set positive limit |
| `burst cannot exceed limit` | Burst too large | Reduce burst value |
| `window must be >= 1` | Invalid window | Set window >= 1 second |

## Best Practices

### 1. Use Environment Variables for Secrets

```yaml
# ✅ Good - Use env var for password
redis:
  url: redis://localhost:6379
  password: ${REDIS_PASSWORD}

# ❌ Bad - Hardcoded password
redis:
  url: redis://localhost:6379
  password: "my-secret-password"
```

### 2. Set Appropriate Timeouts

```yaml
# ✅ Good - Reasonable timeouts
redis:
  timeout: 2s

# ❌ Bad - Too short or too long
redis:
  timeout: 1ms  # Too short
```

### 3. Configure Connection Pooling

```yaml
# ✅ Good - Adequate pool size
redis:
  pool_size: 100
  min_idle_conns: 10

# ❌ Bad - Too small pool
redis:
  pool_size: 5
```

### 4. Use Structured Logging

```yaml
# ✅ Good - JSON for production
logging:
  format: json

# ❌ Bad - Text in production
logging:
  format: text
```

### 5. Enable TLS in Production

```yaml
# ✅ Good - TLS enabled
security:
  tls:
    enabled: true
    cert_file: /etc/tls/cert.pem
    key_file: /etc/tls/key.pem

# ❌ Bad - No TLS
security:
  tls:
    enabled: false
```

## Next Steps

- [Usage Examples (Go)](usage-go.md) - Integrate with Go applications
- [Usage Examples (Python)](usage-python.md) - Integrate with Python applications
- [Usage Examples (Node.js)](usage-nodejs.md) - Integrate with Node.js applications
- [Deployment Guide](../ops/deployment.md) - Deploy to production
