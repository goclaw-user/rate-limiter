# Usage Examples (Node.js)

Integration examples for Node.js applications.

## Installation

```bash
npm install @rate-limiter/client
# or
yarn add @rate-limiter/client
# or
pnpm add @rate-limiter/client
```

## Basic Usage

### Simple Rate Limit Check

```javascript
import { RateLimiterClient } from '@rate-limiter/client';

const client = new RateLimiterClient({
  apiKey: 'your-api-key',
  baseUrl: 'https://api.ratelimiter.com/v1',
  redisUrl: 'redis://localhost:6379'
});

async function checkRateLimit() {
  try {
    const result = await client.check({
      key: 'user:123',
      algorithm: 'token_bucket',
      limit: 100,
      burst: 10,
      window: 60
    });

    if (result.allowed) {
      console.log(`Allowed! Remaining: ${result.remaining}`);
    } else {
      console.log(`Blocked! Retry after: ${result.retryAfter}s`);
    }
  } catch (error) {
    console.error('Error:', error);
  }
}

checkRateLimit();
```

### CommonJS

```javascript
const { RateLimiterClient } = require('@rate-limiter/client');

const client = new RateLimiterClient({
  apiKey: 'your-api-key',
  redisUrl: 'redis://localhost:6379'
});

async function main() {
  const result = await client.check({
    key: 'user:123',
    limit: 100,
    window: 60
  });

  if (result.allowed) {
    console.log('Request allowed');
  }
}

main();
```

## Express Integration

### Express Middleware

```javascript
import express from 'express';
import { RateLimiterClient } from '@rate-limiter/client';

const app = express();

// Initialize rate limiter
const rateLimiter = new RateLimiterClient({
  apiKey: process.env.RATE_LIMITER_API_KEY,
  redisUrl: process.env.REDIS_URL || 'redis://localhost:6379'
});

// Create middleware
const rateLimitMiddleware = async (req, res, next) => {
  try {
    const apiKey = req.headers['x-api-key'] || req.ip;
    const key = `user:${apiKey}`;

    const result = await rateLimiter.check({
      key,
      limit: 100,
      window: 60,
      algorithm: 'token_bucket'
    });

    // Set rate limit headers
    res.setHeader('X-RateLimit-Limit', result.limit);
    res.setHeader('X-RateLimit-Remaining', result.remaining);
    res.setHeader('X-RateLimit-Reset', result.reset);

    if (!result.allowed) {
      res.setHeader('Retry-After', result.retryAfter);
      return res.status(429).json({
        error: 'Rate limit exceeded',
        retryAfter: result.retryAfter
      });
    }

    next();
  } catch (error) {
    console.error('Rate limiter error:', error);
    // Fail open - allow request if rate limiter is down
    next();
  }
};

// Apply middleware
app.use('/api', rateLimitMiddleware);

app.get('/api/data', (req, res) => {
  res.json({ data: 'Hello, World!' });
});

app.listen(3000, () => {
  console.log('Server running on port 3000');
});
```

### Rate Limit Decorator

```javascript
import express from 'express';
import { RateLimiterClient } from '@rate-limiter/client';

const app = express();
const rateLimiter = new RateLimiterClient({ apiKey: 'your-api-key' });

function createRateLimitMiddleware(limit, window) {
  return async (req, res, next) => {
    const apiKey = req.headers['x-api-key'] || req.ip;
    const key = `user:${apiKey}`;

    const result = await rateLimiter.check({ key, limit, window });

    if (!result.allowed) {
      res.setHeader('Retry-After', result.retryAfter);
      return res.status(429).json({ error: 'Rate limit exceeded' });
    }

    next();
  };
}

// Apply to specific routes
app.get('/api/data', createRateLimitMiddleware(100, 60), (req, res) => {
  res.json({ data: 'Hello, World!' });
});

app.get('/api/upload', createRateLimitMiddleware(10, 60), (req, res) => {
  res.json({ status: 'uploaded' });
});
```

### Router-Specific Limits

```javascript
import express from 'express';
import { RateLimiterClient } from '@rate-limiter/client';

const router = express.Router();
const rateLimiter = new RateLimiterClient({ apiKey: 'your-api-key' });

// Rate limit entire router
router.use(async (req, res, next) => {
  const apiKey = req.headers['x-api-key'] || req.ip;
  const result = await rateLimiter.check({
    key: `router:api:${apiKey}`,
    limit: 100,
    window: 60
  });

  if (!result.allowed) {
    return res.status(429).json({ error: 'Rate limit exceeded' });
  }
  next();
});

router.get('/data', (req, res) => res.json({ data: 'Hello' }));
router.post('/data', (req, res) => res.json({ status: 'created' }));

app.use('/api', router);
```

## Fastify Integration

### Fastify Plugin

```javascript
import Fastify from 'fastify';
import fp from 'fastify-plugin';
import { RateLimiterClient } from '@rate-limiter/client';

async function rateLimiterPlugin(fastify, options) {
  const client = new RateLimiterClient({
    apiKey: options.apiKey,
    redisUrl: options.redisUrl
  });

  fastify.decorate('rateLimiter', {
    check: (key, limit, window) => client.check({ key, limit, window })
  });

  fastify.addHook('onRequest', async (request, reply) => {
    // Skip health checks
    if (request.url === '/health') return;

    const apiKey = request.headers['x-api-key'] || request.ip;
    const key = `user:${apiKey}`;

    const result = await client.check({
      key,
      limit: options.limit || 100,
      window: options.window || 60
    });

    reply.header('X-RateLimit-Limit', result.limit);
    reply.header('X-RateLimit-Remaining', result.remaining);
    reply.header('X-RateLimit-Reset', result.reset);

    if (!result.allowed) {
      reply.header('Retry-After', result.retryAfter);
      return reply.code(429).send({ error: 'Rate limit exceeded' });
    }
  });
}

export default fp(rateLimiterPlugin, {
  name: 'rate-limiter'
});

// Usage in app
import Fastify from 'fastify';
import rateLimiterPlugin from './plugins/rateLimiter.js';

const fastify = Fastify();

await fastify.register(rateLimiterPlugin, {
  apiKey: process.env.RATE_LIMITER_API_KEY,
  limit: 100,
  window: 60
});

fastify.get('/api/data', async (request, reply) => {
  return { data: 'Hello, World!' };
});

await fastify.listen({ port: 3000 });
```

## NestJS Integration

### Guard

```typescript
import { Injectable, CanActivate, ExecutionContext } from '@nestjs/common';
import { RateLimiterClient } from '@rate-limiter/client';

@Injectable()
export class RateLimitGuard implements CanActivate {
  private client = new RateLimiterClient({
    apiKey: process.env.RATE_LIMITER_API_KEY
  });

  async canActivate(context: ExecutionContext): Promise<boolean> {
    const request = context.switchToHttp().getRequest();
    const apiKey = request.headers['x-api-key'] || request.ip;
    const key = `user:${apiKey}`;

    const result = await this.client.check({
      key,
      limit: 100,
      window: 60
    });

    if (!result.allowed) {
      throw new Error('Rate limit exceeded');
    }

    return true;
  }
}

// Apply guard to controller
import { Controller, Get, UseGuards } from '@nestjs/common';

@Controller('api')
@UseGuards(RateLimitGuard)
export class ApiController {
  @Get('data')
  getData() {
    return { data: 'Hello, World!' };
  }
}
```

### Custom Decorator

```typescript
import { SetMetadata, createParamDecorator, ExecutionContext } from '@nestjs/common';
import { RateLimiterClient } from '@rate-limiter/client';

export const RATE_LIMIT_KEY = 'rate_limit';

export const RateLimit = (limit: number, window: number) =>
  SetMetadata(RATE_LIMIT_KEY, { limit, window });

@Injectable()
export class RateLimitInterceptor implements NestInterceptor {
  private client = new RateLimiterClient({
    apiKey: process.env.RATE_LIMITER_API_KEY
  });

  intercept(context: ExecutionContext, next: CallHandler): Observable<any> {
    const request = context.switchToHttp().getRequest();
    const limitConfig = Reflector.get(RATE_LIMIT_KEY, context.getHandler());

    if (!limitConfig) {
      return next.handle();
    }

    const apiKey = request.headers['x-api-key'] || request.ip;
    const key = `user:${apiKey}`;

    return from(this.client.check({
      key,
      limit: limitConfig.limit,
      window: limitConfig.window
    })).pipe(
      tap(result => {
        if (!result.allowed) {
          throw new HttpException('Rate limit exceeded', 429);
        }
      }),
      switchMap(() => next.handle())
    );
  }
}

// Use in controller
@Controller('api')
@UseInterceptors(RateLimitInterceptor)
export class ApiController {
  @Get('data')
  @RateLimit(100, 60)
  getData() {
    return { data: 'Hello, World!' };
}
```

## Next.js Integration

### API Route Middleware

```typescript
// pages/api/data.ts
import type { NextApiRequest, NextApiResponse } from 'next';
import { RateLimiterClient } from '@rate-limiter/client';

const rateLimiter = new RateLimiterClient({
  apiKey: process.env.RATE_LIMITER_API_KEY
});

export default async function handler(
  req: NextApiRequest,
  res: NextApiResponse
) {
  const apiKey = req.headers['x-api-key'] || req.socket.remoteAddress || 'anonymous';
  const key = `user:${apiKey}`;

  try {
    const result = await rateLimiter.check({
      key,
      limit: 100,
      window: 60
    });

    res.setHeader('X-RateLimit-Limit', String(result.limit));
    res.setHeader('X-RateLimit-Remaining', String(result.remaining));
    res.setHeader('X-RateLimit-Reset', String(result.reset));

    if (!result.allowed) {
      res.setHeader('Retry-After', String(result.retryAfter));
      return res.status(429).json({ error: 'Rate limit exceeded' });
    }

    res.status(200).json({ data: 'Hello, World!' });
  } catch (error) {
    console.error('Rate limiter error:', error);
    res.status(500).json({ error: 'Internal server error' });
  }
}
```

### Middleware Pattern

```typescript
// lib/rateLimit.ts
import { RateLimiterClient } from '@rate-limiter/client';

const client = new RateLimiterClient({
  apiKey: process.env.RATE_LIMITER_API_KEY
});

export async function rateLimit(
  req: Request,
  limit: number = 100,
  window: number = 60
): Promise<boolean> {
  const apiKey = req.headers.get('x-api-key') || 'anonymous';
  const key = `user:${apiKey}`;

  const result = await client.check({ key, limit, window });
  return result.allowed;
}

// Usage in route
import { rateLimit } from '@/lib/rateLimit';

export async function GET(req: Request) {
  const allowed = await rateLimit(req, 100, 60);

  if (!allowed) {
    return Response.json(
      { error: 'Rate limit exceeded' },
      { status: 429 }
    );
  }

  return Response.json({ data: 'Hello, World!' });
}
```

## Advanced Usage

### Tiered Rate Limiting

```javascript
import { RateLimiterClient } from '@rate-limiter/client';

const TIER_CONFIGS = {
  free: { limit: 100, window: 60, burst: 5 },
  basic: { limit: 1000, window: 60, burst: 50 },
  pro: { limit: 10000, window: 60, burst: 200 },
  enterprise: { limit: 100000, window: 60, burst: 1000 }
};

class TieredRateLimiter {
  constructor(apiKey) {
    this.client = new RateLimiterClient({ apiKey });
  }

  async checkTier(tier, userId) {
    const config = TIER_CONFIGS[tier] || TIER_CONFIGS.free;

    const result = await this.client.check({
      key: `${tier}:user:${userId}`,
      limit: config.limit,
      window: config.window,
      burst: config.burst
    });

    return result;
  }
}

// Usage
const limiter = new TieredRateLimiter('your-api-key');
const result = await limiter.checkTier('pro', 'user:123');
```

### Composite Rate Limits

```javascript
async function checkCompositeLimits(client, apiKey, ipAddress) {
  // Check multiple limits in parallel
  const [userLimit, ipLimit, globalLimit] = await Promise.all([
    client.check({ key: `user:${apiKey}`, limit: 100, window: 60 }),
    client.check({ key: `ip:${ipAddress}`, limit: 1000, window: 60 }),
    client.check({ key: 'global:api', limit: 10000, window: 60 })
  ]);

  // All limits must pass
  if (!userLimit.allowed || !ipLimit.allowed || !globalLimit.allowed) {
    const retryAfter = Math.max(
      userLimit.retryAfter,
      ipLimit.retryAfter,
      globalLimit.retryAfter
    );
    return { allowed: false, retryAfter };
  }

  return { allowed: true, userLimit };
}
```

### Circuit Breaker Pattern

```javascript
class CircuitBreaker {
  constructor(failureThreshold = 5, timeout = 60000) {
    this.failureThreshold = failureThreshold;
    this.timeout = timeout;
    this.failures = 0;
    this.lastFailure = null;
    this.state = 'closed'; // closed, open, half-open
  }

  async execute(fn) {
    if (this.state === 'open') {
      if (Date.now() - this.lastFailure > this.timeout) {
        this.state = 'half-open';
      } else {
        throw new Error('Circuit breaker is open');
      }
    }

    try {
      const result = await fn();

      if (this.state === 'half-open') {
        this.state = 'closed';
        this.failures = 0;
      }

      return result;
    } catch (error) {
      this.failures++;
      this.lastFailure = Date.now();

      if (this.failures >= this.failureThreshold) {
        this.state = 'open';
      }

      throw error;
    }
  }
}

// Usage
const circuitBreaker = new CircuitBreaker();
const rateLimiter = new RateLimiterClient({ apiKey: 'your-api-key' });

async function safeRateLimit(key, limit, window) {
  return circuitBreaker.execute(() =>
    rateLimiter.check({ key, limit, window })
  );
}
```

### Retry with Exponential Backoff

```javascript
async function retryWithBackoff(fn, maxRetries = 3) {
  let lastError;

  for (let attempt = 0; attempt < maxRetries; attempt++) {
    try {
      return await fn();
    } catch (error) {
      lastError = error;

      // Don't retry on rate limit exceeded
      if (error.code === 'RATE_LIMIT_EXCEEDED') {
        throw error;
      }

      // Retry on other errors with backoff
      if (attempt < maxRetries - 1) {
        const backoffMs = Math.pow(2, attempt) * 1000;
        await new Promise(resolve => setTimeout(resolve, backoffMs));
      }
    }
  }

  throw lastError;
}

// Usage
const client = new RateLimiterClient({ apiKey: 'your-api-key' });

async function checkRateLimit(key) {
  return retryWithBackoff(() =>
    client.check({ key, limit: 100, window: 60 })
  );
}
```

## Error Handling

### Comprehensive Error Handler

```javascript
import { RateLimiterClient, RateLimitError, ConnectionError } from '@rate-limiter/client';

class SafeRateLimiter {
  constructor(apiKey) {
    this.client = new RateLimiterClient({ apiKey });
  }

  async checkLimit(key, limit, window, maxRettries = 3) {
    let attempt = 0;

    while (attempt < maxRetries) {
      try {
        const result = await this.client.check({ key, limit, window });
        return result;

      } catch (error) {
        // Rate limit exceeded - don't retry
        if (error instanceof RateLimitError) {
          return error.result;
        }

        // Connection error - retry
        if (error instanceof ConnectionError) {
          attempt++;
          if (attempt >= maxRetries) throw error;

          const backoff = Math.pow(2, attempt) * 1000;
          await new Promise(resolve => setTimeout(resolve, backoff));
          continue;
        }

        // Other errors - don't retry
        throw error;
      }
    }

    throw new Error('Max retries exceeded');
  }
}
```

## Testing

### Mock Testing with Jest

```javascript
import { RateLimiterClient } from '@rate-limiter/client';

jest.mock('@rate-limiter/client');

describe('Rate Limiter', () => {
  it('should allow requests within limit', async () => {
    const mockClient = new RateLimiterClient();
    mockClient.check.mockResolvedValue({
      allowed: true,
      remaining: 99,
      limit: 100,
      window: 60
    });

    const result = await mockClient.check({
      key: 'test:user',
      limit: 100,
      window: 60
    });

    expect(result.allowed).toBe(true);
    expect(result.remaining).toBe(99);
  });
});
```

### Performance Testing

```javascript
import { RateLimiterClient } from '@rate-limiter/client';

async function benchmark() {
  const client = new RateLimiterClient({
    apiKey: 'test-key',
    redisUrl: 'redis://localhost:6379'
  });

  const iterations = 1000;
  const start = Date.now();

  for (let i = 0; i < iterations; i++) {
    await client.check({
      key: `test:${i}`,
      limit: 100,
      window: 60
    });
  }

  const elapsed = Date.now() - start;
  const reqPerSec = (iterations / elapsed) * 1000;

  console.log(`Completed ${iterations} checks in ${elapsed}ms`);
  console.log(`Average: ${reqPerSec.toFixed(2)} req/s`);
}

benchmark();
```

## Configuration

### Environment Variables

```javascript
// .env
RATE_LIMITER_API_KEY=your-api-key
RATE_LIMITER_BASE_URL=https://api.ratelimiter.com/v1
RATE_LIMITER_DEFAULT_LIMIT=100
RATE_LIMITER_DEFAULT_WINDOW=60
REDIS_URL=redis://localhost:6379

// config.js
export const config = {
  rateLimiter: {
    apiKey: process.env.RATE_LIMITER_API_KEY,
    baseUrl: process.env.RATE_LIMITER_BASE_URL || 'https://api.ratelimiter.com/v1',
    defaultLimit: parseInt(process.env.RATE_LIMITER_DEFAULT_LIMIT || '100'),
    defaultWindow: parseInt(process.env.RATE_LIMITER_DEFAULT_WINDOW || '60')
  },
  redis: {
    url: process.env.REDIS_URL || 'redis://localhost:6379'
  }
};
```

## Next Steps

- [Configuration Reference](configuration.md) - Full configuration options
- [API Reference](../api/overview.md) - API documentation
- [Deployment Guide](../ops/deployment.md) - Production deployment
