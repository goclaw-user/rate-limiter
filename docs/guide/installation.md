# Installation Guide

Get the Rate Limiter installed in your environment.

## Prerequisites

- **Redis**: Version 6.0 or higher
- **Network**: Outbound access to Redis and rate limiter API
- **Memory**: At least 512MB available
- **Storage**: Minimal (depends on Redis configuration)

## Docker Installation

### Quick Start

```bash
# Pull the image
docker pull rate-limiter:1.0.0

# Run with default settings
docker run -d \
  --name rate-limiter \
  -p 8080:8080 \
  -p 9090:9090 \
  -e REDIS_URL=redis://host.docker.internal:6379 \
  rate-limiter:1.0.0
```

### Docker Compose

Create `docker-compose.yml`:

```yaml
version: '3.8'

services:
  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data
    command: redis-server --appendonly yes

  rate-limiter:
    image: rate-limiter:1.0.0
    ports:
      - "8080:8080"
      - "9090:9090"
    environment:
      - REDIS_URL=redis://redis:6379
      - LOG_LEVEL=info
      - METRICS_ENABLED=true
    depends_on:
      - redis
    restart: unless-stopped

volumes:
  redis_data:
```

Run it:

```bash
docker-compose up -d
```

### Environment Variables

| Variable | Description | Default | Required |
|----------|-------------|---------|----------|
| `REDIS_URL` | Redis connection URL | - | Yes |
| `LISTEN_ADDR` | Server listen address | `:8080` | No |
| `LOG_LEVEL` | Logging level | `info` | No |
| `METRICS_ENABLED` | Enable Prometheus metrics | `true` | No |
| `METRICS_ADDR` | Metrics server address | `:9090` | No |
| `DEFAULT_LIMIT` | Default rate limit | `100` | No |
| `DEFAULT_WINDOW` | Default window (seconds) | `60` | No |
| `DEFAULT_ALGORITHM` | Default algorithm | `token_bucket` | No |

## Kubernetes Installation

### Helm Chart

```bash
# Add the Helm repository
helm repo add sdlc https://charts.sdlc-team.com
helm repo update

# Install the chart
helm install rate-limiter sdlc/rate-limiter \
  --namespace rate-limiter \
  --create-namespace \
  --set redis.enabled=true \
  --set redis.cluster.enabled=false
```

### Custom Values

Create `values.yaml`:

```yaml
replicaCount: 3

image:
  repository: rate-limiter
  tag: "1.0.0"
  pullPolicy: IfNotPresent

service:
  type: LoadBalancer
  port: 8080

redis:
  enabled: true
  host: "redis"
  port: 6379

config:
  logLevel: info
  defaultLimit: 100
  defaultWindow: 60
  defaultAlgorithm: token_bucket

resources:
  requests:
    cpu: 100m
    memory: 128Mi
  limits:
    cpu: 500m
    memory: 256Mi

autoscaling:
  enabled: true
  minReplicas: 3
  maxReplicas: 10
  targetCPUUtilizationPercentage: 70
  targetMemoryUtilizationPercentage: 80
```

Install with custom values:

```bash
helm install rate-limiter sdlc/rate-limiter \
  -f values.yaml \
  --namespace rate-limiter
```

## Binary Installation

### Linux

```bash
# Download
wget https://github.com/sdlc-team/rate-limiter/releases/download/v1.0.0/rate-limiter-linux-amd64

# Verify checksum
wget https://github.com/sdlc-team/rate-limiter/releases/download/v1.0.0/rate-limiter-linux-amd64.sha256
sha256sum -c rate-limiter-linux-amd64.sha256

# Make executable
chmod +x rate-limiter-linux-amd64

# Move to PATH
sudo mv rate-limiter-linux-amd64 /usr/local/bin/rate-limiter

# Run
rate-limiter --redis-url=redis://localhost:6379
```

### macOS

```bash
# Download using Homebrew
brew tap sdlc-team/rate-limiter
brew install rate-limiter

# Or download manually
wget https://github.com/sdlc-team/rate-limiter/releases/download/v1.0.0/rate-limiter-darwin-amd64
chmod +x rate-limiter-darwin-amd64
sudo mv rate-limiter-darwin-amd64 /usr/local/bin/rate-limiter

# Run
rate-limiter --redis-url=redis://localhost:6379
```

### Windows

```powershell
# Download
Invoke-WebRequest -Uri "https://github.com/sdlc-team/rate-limiter/releases/download/v1.0.0/rate-limiter-windows-amd64.exe" -OutFile "rate-limiter.exe"

# Run
.\rate-limiter.exe --redis-url=redis://localhost:6379
```

## Build from Source

### Prerequisites

- Go 1.21 or higher
- Make
- Git

### Build Steps

```bash
# Clone the repository
git clone https://github.com/sdlc-team/rate-limiter.git
cd rate-limiter

# Build
make build

# The binary will be in ./bin/
./bin/rate-limiter --help

# Run
./bin/rate-limiter --redis-url=redis://localhost:6379
```

### Build Options

```bash
# Build for specific platforms
make build-linux-amd64
make build-linux-arm64
make build-darwin-amd64
make build-darwin-arm64
make build-windows-amd64

# Build all platforms
make build-all
```

## Cloud Installation

### AWS

#### ECS (Elastic Container Service)

Create task definition:

```json
{
  "family": "rate-limiter",
  "containerDefinitions": [
    {
      "name": "rate-limiter",
      "image": "rate-limiter:1.0.0",
      "memory": 256,
      "cpu": 256,
      "essential": true,
      "portMappings": [
        {
          "containerPort": 8080,
          "protocol": "tcp"
        },
        {
          "containerPort": 9090,
          "protocol": "tcp"
        }
      ],
      "environment": [
        {
          "name": "REDIS_URL",
          "value": "redis://your-redis-cluster.xxxxx.0001.use1.cache.amazonaws.com:6379"
        }
      ]
    }
  ]
}
```

#### EKS (Elastic Kubernetes Service)

Use the Helm chart with EKS-specific values:

```yaml
# values-eks.yaml
service:
  annotations:
    service.beta.kubernetes.io/aws-load-balancer-type: "nlb"
    service.beta.kubernetes.io/aws-load-balancer-cross-zone-load-balancing-enabled: "true"

ingress:
  enabled: true
  annotations:
    kubernetes.io/ingress.class: "alb"
    alb.ingress.kubernetes.io/scheme: "internet-facing"
  hosts:
    - host: api.ratelimiter.example.com
      paths: [/v1]
```

Deploy:

```bash
helm install rate-limiter sdlc/rate-limiter \
  -f values-eks.yaml \
  --namespace rate-limiter
```

### Google Cloud

#### Cloud Run

```bash
# Build and deploy
gcloud run deploy rate-limiter \
  --image rate-limiter:1.0.0 \
  --platform managed \
  --region us-central1 \
  --allow-unauthenticated \
  --set-env-vars=REDIS_URL=redis://your-redis:6379 \
  --memory=512Mi \
  --cpu=1 \
  --min-instances=0 \
  --max-instances=10
```

#### GKE (Google Kubernetes Engine)

```bash
# Configure kubectl for GKE
gcloud container clusters get-credentials your-cluster --region us-central1

# Deploy with Helm
helm install rate-limiter sdlc/rate-limiter \
  --set redis.enabled=true \
  --namespace rate-limiter \
  --create-namespace
```

### Azure

#### Container Instances

```bash
az container create \
  --resource-group myResourceGroup \
  --name rate-limiter \
  --image rate-limiter:1.0.0 \
  --cpu 1 \
  --memory 1 \
  --ports 8080 9090 \
  --environment-variables REDIS_URL=redis://your-redis:6379
```

#### AKS (Azure Kubernetes Service)

```bash
# Configure kubectl for AKS
az aks get-credentials --resource-group myResourceGroup --name myAKSCluster

# Deploy with Helm
helm install rate-limiter sdlc/rate-limiter \
  --set redis.enabled=true \
  --namespace rate-limiter \
  --create-namespace
```

## Verification

### Health Check

```bash
# Check if the service is running
curl http://localhost:8080/health

# Expected response
{
  "status": "healthy",
  "redis": "connected",
  "uptime": 123
}
```

### Test Rate Limiting

```bash
curl -X POST http://localhost:8080/v1/check \
  -H "Content-Type: application/json" \
  -d '{
    "key": "test-user",
    "limit": 10,
    "window": 60
  }'
```

### Check Metrics

```bash
curl http://localhost:9090/metrics
```

## Upgrading

### Docker

```bash
# Pull new image
docker pull rate-limiter:1.1.0

# Stop and remove old container
docker stop rate-limiter
docker rm rate-limiter

# Run new container
docker run -d \
  --name rate-limiter \
  -p 8080:8080 \
  -p 9090:9090 \
  -e REDIS_URL=redis://host.docker.internal:6379 \
  rate-limiter:1.1.0
```

### Kubernetes

```bash
# Upgrade Helm release
helm upgrade rate-limiter sdlc/rate-limiter \
  --namespace rate-limiter \
  --set image.tag=1.1.0

# Or using values file
helm upgrade rate-limiter sdlc/rate-limiter \
  -f values.yaml \
  --namespace rate-limiter
```

## Uninstallation

### Docker

```bash
docker stop rate-limiter
docker rm rate-limiter
docker rmi rate-limiter:1.0.0
```

### Kubernetes

```bash
# Uninstall Helm release
helm uninstall rate-limiter --namespace rate-limiter

# Delete namespace (optional)
kubectl delete namespace rate-limiter
```

## Troubleshooting

### Connection Refused

**Problem**: Cannot connect to rate limiter

**Solution**:
- Check if Redis is running: `redis-cli ping`
- Verify REDIS_URL is correct
- Check network connectivity

### High Memory Usage

**Problem**: Rate limiter using too much memory

**Solution**:
- Increase Redis memory limit
- Reduce default limit/window
- Enable Redis eviction policy

### Slow Performance

**Problem**: High latency on rate limit checks

**Solution**:
- Ensure Redis is in same region
- Increase Redis connection pool
- Enable Redis pipelining

See the [Troubleshooting Guide](../ops/troubleshooting.md) for more details.

## Next Steps

- [Configuration Guide](configuration.md) - Configure rate limiter for your needs
- [Usage Examples (Go)](usage-go.md) - Integrate with Go applications
- [Usage Examples (Python)](usage-python.md) - Integrate with Python applications
- [Usage Examples (Node.js)](usage-nodejs.md) - Integrate with Node.js applications
- [Deployment Guide](../ops/deployment.md) - Deploy to production
