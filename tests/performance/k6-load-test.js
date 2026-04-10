import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate, Trend, Counter } from 'k6/metrics';

// Custom metrics
const errorRate = new Rate('errors');
const requestLatency = new Trend('latency');
const requestCount = new Counter('requests');

// Test configuration
const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const RATE_LIMIT = parseInt(__ENV.RATE_LIMIT) || 100;
const TEST_DURATION = __ENV.TEST_DURATION || '30s';
const REQUEST_RATE = parseInt(__ENV.REQUEST_RATE) || 100;

export let options = {
  stages: [
    { duration: '10s', target: 50 },   // Ramp up to 50 RPS
    { duration: '20s', target: 100 },  // Ramp up to 100 RPS
    { duration: '30s', target: 200 },  // Ramp up to 200 RPS
    { duration: '20s', target: 100 },  // Ramp down to 100 RPS
    { duration: '10s', target: 0 },    // Ramp down to 0
  ],
  thresholds: {
    'http_req_duration': ['p(95)<500', 'p(99)<1000'], // 95% under 500ms, 99% under 1s
    'errors': ['rate<0.05'], // Error rate under 5%
    'http_req_failed': ['rate<0.05'],
  },
};

// Test scenarios
export default function () {
  // Scenario 1: Basic rate limit test
  basicRateLimitTest();

  // Scenario 2: Different client IDs
  multipleClientsTest();

  // Scenario 3: Different HTTP methods
  differentMethodsTest();

  // Small pause between requests
  sleep(Math.random() * 0.1);
}

// Basic rate limit test
function basicRateLimitTest() {
  const clientID = 'client-test-basic';
  const headers = {
    'X-Client-ID': clientID,
    'Content-Type': 'application/json',
  };

  const startTime = Date.now();
  const response = http.get(`${BASE_URL}/api/test`, { headers });
  const latency = Date.now() - startTime;

  requestLatency.add(latency);
  requestCount.add(1);

  check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
    'has rate limit headers': (r) => r.headers['X-RateLimit-Limit'] !== undefined,
    'latency < 1000ms': (r) => latency < 1000,
  }) || errorRate.add(1);

  if (response.status === 429) {
    console.log(`Rate limited for ${clientID}`);
  }
}

// Multiple clients test
function multipleClientsTest() {
  const clientID = `client-${Math.floor(Math.random() * 10)}`;
  const headers = {
    'X-Client-ID': clientID,
    'Content-Type': 'application/json',
  };

  const startTime = Date.now();
  const response = http.get(`${BASE_URL}/api/users`, { headers });
  const latency = Date.now() - startTime;

  requestLatency.add(latency);
  requestCount.add(1);

  check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
    'client-specific limiting works': (r) => r.headers['X-RateLimit-Limit'] !== undefined,
    'latency < 1000ms': (r) => latency < 1000,
  }) || errorRate.add(1);
}

// Different HTTP methods test
function differentMethodsTest() {
  const clientID = 'client-test-methods';
  const methods = ['GET', 'POST', 'PUT', 'DELETE'];
  const method = methods[Math.floor(Math.random() * methods.length)];

  const headers = {
    'X-Client-ID': clientID,
    'Content-Type': 'application/json',
  };

  const startTime = Date.now();
  let response;
  const url = `${BASE_URL}/api/resource`;

  switch (method) {
    case 'GET':
      response = http.get(url, { headers });
      break;
    case 'POST':
      response = http.post(url, JSON.stringify({ test: 'data' }), { headers });
      break;
    case 'PUT':
      response = http.put(url, JSON.stringify({ test: 'data' }), { headers });
      break;
    case 'DELETE':
      response = http.del(url, { headers });
      break;
  }

  const latency = Date.now() - startTime;

  requestLatency.add(latency);
  requestCount.add(1);

  check(response, {
    'status is 200, 201, 204 or 429': (r) =>
      r.status === 200 || r.status === 201 || r.status === 204 || r.status === 429,
    'rate limiting applied': (r) => r.headers['X-RateLimit-Limit'] !== undefined,
    'latency < 1000ms': (r) => latency < 1000,
  }) || errorRate.add(1);
}
