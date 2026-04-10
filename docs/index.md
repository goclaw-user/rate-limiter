# Rate Limiter Documentation

[![Version](https://img.shields.io/badge/version-1.0.0-blue)](/changelog/)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![API](https://img.shields.io/badge/OpenAPI-3.1.0-orange)](api/openapi-spec.md)

A high-performance, distributed rate limiter service designed to protect APIs, prevent abuse, and ensure fair resource allocation.

## Features

- **Multiple Algorithms**: Token bucket, leaky bucket, fixed window, sliding window
- **Distributed Architecture**: Redis-backed with support for multi-region deployments
- **Flexible Configuration**: Per-client, per-endpoint, and global rate limits
- **Real-time Metrics**: Comprehensive monitoring and observability
- **High Performance**: Handles 100,000+ requests/second with sub-millisecond latency
- **Protocol Agnostic**: Works with HTTP, gRPC, WebSocket, and custom protocols

## Quick Start

```bash
# Install via Docker
docker run -d \
  -p 8080:8080 \
  -e REDIS_URL=redis://localhost:6379 \
  rate-limiter:1.0.0

# Check a rate limit
curl -X POST http://localhost:8080/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-key" \
  -d '{"key": "user:123", "limit": 100, "window": 60}'
```

## Documentation

- **[Quick Start Guide](quick-start.md)** - Get up and running in 5 minutes
- **[API Reference](api/overview.md)** - Complete API documentation with OpenAPI spec
- **[User Guide](guide/installation.md)** - Installation, configuration, and usage examples
- **[Operator Guide](ops/deployment.md)** - Deployment, scaling, and operations
- **[Architecture](arch/overview.md)** - System design and algorithm explanations

## Architecture Overview

```mermaid
graph TB
    Client[Client Application]
    LB[Load Balancer]
    RL[Rate Limiter Cluster]
    Redis[Redis Cluster]
    Metrics[Metrics & Monitoring]

    Client --> LB
    LB --> RL
    RL --> Redis
    RL --> Metrics

    style RL fill:#6366f1
    style Redis fill:#dc2626
    style Metrics fill:#16a34a
```

## Key Concepts

### Rate Limiting Algorithms

- **Token Bucket**: Allows bursts while maintaining average rate
- **Leaky Bucket**: Smooths traffic and prevents bursts
- **Fixed Window**: Simple time-based limits
- **Sliding Window**: More accurate tracking with rolling windows

### Limit Scopes

- **Global**: Applied across all requests
- **Per Client**: Based on API key, IP, or user ID
- **Per Endpoint**: Different limits for different routes
- **Composite**: Multiple limits combined with AND/OR logic

## Performance Characteristics

| Metric | Value |
|--------|-------|
| Max Throughput | 100,000+ req/s |
| Latency (p50) | < 1ms |
| Latency (p99) | < 5ms |
| Memory Usage | ~50MB per instance |
| Storage | Redis (scales horizontally) |

## Version Management

Documentation is versioned and maintained alongside releases. See the [Changelog](changelog.md) for version history.

## Support

- **Issues**: [GitHub Issues](https://github.com/sdlc-team/rate-limiter/issues)
- **Discussions**: [GitHub Discussions](https://github.com/sdlc-team/rate-limiter/discussions)
- **Email**: support@sdlc-team.com

## License

MIT License - see [LICENSE](LICENSE) for details.
