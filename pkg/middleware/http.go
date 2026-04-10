package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/company/rate-limiter/pkg/limiter"
	"go.uber.org/zap"
)

const (
	// Headers
	HeaderRateLimitLimit     = "X-RateLimit-Limit"
	HeaderRateLimitRemaining = "X-RateLimit-Remaining"
	HeaderRateLimitReset     = "X-RateLimit-RateLimit-Reset"
	HeaderRateLimitResetAfter = "X-RateLimit-Reset-After"
	HeaderRetryAfter         = "Retry-After"

	// Default policy ID
	DefaultPolicyID = "default"
)

// Config configures the rate limiting middleware
type Config struct {
	// ClientIDExtractor extracts the client ID from the request
	ClientIDExtractor func(*gin.Context) string
	// PolicyIDExtractor extracts the policy ID from the request
	PolicyIDExtractor func(*gin.Context) string
	// DefaultPolicyID is the fallback policy ID
	DefaultPolicyID string
	// OnDenied is called when a request is rate limited
	OnDenied func(*gin.Context, *limiter.CheckResponse)
	// OnError is called when an error occurs
	OnError func(*gin.Context, error)
	// Logger for middleware logging
	Logger *zap.Logger
	// TrustProxy enables X-Forwarded-For header parsing
	TrustProxy bool
	// ExcludePaths is a list of paths to exclude from rate limiting
	ExcludePaths []string
}

// Middleware is the rate limiting middleware
type Middleware struct {
	limiter limiter.Limiter
	config  *Config
	logger  *zap.Logger
}

// New creates a new rate limiting middleware
func New(limiter limiter.Limiter, config *Config) *Middleware {
	if config == nil {
		config = &Config{}
	}

	if config.DefaultPolicyID == "" {
		config.DefaultPolicyID = DefaultPolicyID
	}

	logger := config.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	m := &Middleware{
		limiter: limiter,
		config:  config,
		logger:  logger.With(zap.String("component", "middleware")),
	}

	// Set default extractors if not provided
	if config.ClientIDExtractor == nil {
		config.ClientIDExtractor = m.defaultClientIDExtractor
	}

	if config.PolicyIDExtractor == nil {
		config.PolicyIDExtractor = m.defaultPolicyIDExtractor
	}

	return m
}

// Handler returns a Gin middleware handler
func (m *Middleware) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Check if path is excluded
		for _, path := range m.config.ExcludePaths {
			if c.Request.URL.Path == path {
				c.Next()
				return
			}
		}

		// Extract client ID
		clientID := m.config.ClientIDExtractor(c)
		if clientID == "" {
			m.logger.Warn("Failed to extract client ID, using IP fallback")
			clientID = c.ClientIP()
		}

		// Extract policy ID
		policyID := m.config.PolicyIDExtractor(c)
		if policyID == "" {
			policyID = m.config.DefaultPolicyID
		}

		// Perform rate limit check
		req := &limiter.CheckRequest{
			ClientID: clientID,
			PolicyID: policyID,
			Context: map[string]interface{}{
				"method":  c.Request.Method,
				"path":    c.Request.URL.Path,
				"user_agent": c.Request.UserAgent(),
			},
		}

		resp, err := m.limiter.Check(c.Request.Context(), req)
		if err != nil {
			m.logger.Error("Rate limit check failed",
				zap.String("client_id", clientID),
				zap.String("policy_id", policyID),
				zap.Error(err),
			)

			if m.config.OnError != nil {
				m.config.OnError(c, err)
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{
					"error": "rate_limit_error",
					"message": "Failed to check rate limit",
				})
			}
			c.Abort()
			return
		}

		// Set response headers
		m.setHeaders(c, resp)

		// Check if request is allowed
		if !resp.Allowed {
			m.logger.Debug("Request rate limited",
				zap.String("client_id", clientID),
				zap.String("policy_id", policyID),
				zap.Int("retry_after", resp.RetryAfter),
			)

			if m.config.OnDenied != nil {
				m.config.OnDenied(c, resp)
			} else {
				c.JSON(http.StatusTooManyRequests, gin.H{
					"error": "rate_limit_exceeded",
					"message": "Rate limit exceeded",
					"retry_after": resp.RetryAfter,
				})
			}
			c.Abort()
			return
		}

		c.Next()
	}
}

// setHeaders sets rate limit response headers
func (m *Middleware) setHeaders(c *gin.Context, resp *limiter.CheckResponse) {
	c.Header(HeaderRateLimitLimit, strconv.Itoa(resp.TokensCapacity))
	c.Header(HeaderRateLimitRemaining, strconv.Itoa(resp.TokensRemaining))
	c.Header(HeaderRateLimitReset, strconv.FormatInt(resp.ResetAt, 10))
	c.Header(HeaderRateLimitResetAfter, strconv.Itoa(int(time.Until(time.Unix(resp.ResetAt, 0)).Seconds())))

	if resp.RetryAfter > 0 {
		c.Header(HeaderRetryAfter, strconv.Itoa(resp.RetryAfter))
	}
}

// defaultClientIDExtractor extracts client ID from various sources
func (m *Middleware) defaultClientIDExtractor(c *gin.Context) string {
	// Check for API key in header
	if apiKey := c.GetHeader("X-API-Key"); apiKey != "" {
		return "api:" + apiKey
	}

	// Check for API key in query
	if apiKey := c.Query("api_key"); apiKey != "" {
		return "api:" + apiKey
	}

	// Check for auth header
	if auth := c.GetHeader("Authorization"); auth != "" {
		// Extract token from Bearer auth
		if len(auth) > 7 && auth[:7] == "Bearer " {
			return "bearer:" + auth[7:]
		}
		return "auth:" + auth
	}

	// Fall back to IP address
	if m.config.TrustProxy {
		if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
			// Use first IP in the chain
			return "ip:" + xff
		}
	}

	return "ip:" + c.ClientIP()
}

// defaultPolicyIDExtractor extracts policy ID from request context
func (m *Middleware) defaultPolicyIDExtractor(c *gin.Context) string {
	// Check for policy in header
	if policy := c.GetHeader("X-RateLimit-Policy"); policy != "" {
		return policy
	}

	// Check for policy in query
	if policy := c.Query("policy"); policy != "" {
		return policy
	}

	return m.config.DefaultPolicyID
}

// Extractors provide common client ID extraction strategies

// ByAPIKey extracts client ID from X-API-Key header or query
func ByAPIKey(c *gin.Context) string {
	if apiKey := c.GetHeader("X-API-Key"); apiKey != "" {
		return "api:" + apiKey
	}
	if apiKey := c.Query("api_key"); apiKey != "" {
		return "api:" + apiKey
	}
	return ""
}

// ByUserID extracts client ID from a user ID header or query
func ByUserID(c *gin.Context) string {
	if userID := c.GetHeader("X-User-ID"); userID != "" {
		return "user:" + userID
	}
	if userID := c.Query("user_id"); userID != "" {
		return "user:" + userID
	}
	return ""
}

// ByIP extracts client ID from IP address
func ByIP(c *gin.Context) string {
	return "ip:" + c.ClientIP()
}

// ByBearerToken extracts client ID from Authorization Bearer token
func ByBearerToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if len(auth) > 7 && auth[:7] == "Bearer " {
		return "bearer:" + auth[7:]
	}
	return ""
}

// CombinedExtractor combines multiple extractors, trying them in order
func CombinedExtractor(extractors ...func(*gin.Context) string) func(*gin.Context) string {
	return func(c *gin.Context) string {
		for _, extractor := range extractors {
			if id := extractor(c); id != "" {
				return id
			}
		}
		return ""
	}
}
