package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/company/rate-limiter/pkg/limiter"
	"go.uber.org/zap"
)

// Handler handles rate limiter API endpoints
type Handler struct {
	limiter limiter.Limiter
	logger  *zap.Logger
}

// NewHandler creates a new API handler
func NewHandler(limiter limiter.Limiter, logger *zap.Logger) *Handler {
	return &Handler{
		limiter: limiter,
		logger:  logger.With(zap.String("component", "api")),
	}
}

// RegisterRoutes registers all API routes
func (h *Handler) RegisterRoutes(router *gin.Engine) {
	v1 := router.Group("/v1")
	{
		// Rate limiting endpoints
		rateLimit := v1.Group("/")
		{
			rateLimit.POST("/check", h.CheckRateLimit)
			rateLimit.POST("/batch-check", h.BatchCheckRateLimit)
		}

		// Admin endpoints
		admin := v1.Group("/admin")
		{
			// Policy management
			admin.GET("/policies", h.ListPolicies)
			admin.POST("/policies", h.CreatePolicy)
			admin.GET("/policies/:policy_id", h.GetPolicy)
			admin.PUT("/policies/:policy_id", h.UpdatePolicy)
			admin.DELETE("/policies/:policy_id", h.DeletePolicy)

			// Client policy management
			admin.GET("/clients/:client_id/policies", h.GetClientPolicies)
			admin.PUT("/clients/:client_id/policies", h.AssignClientPolicies)

			// System status
			admin.GET("/status", h.GetStatus)
		}

		// Metrics and health
		v1.GET("/metrics", h.GetMetrics)
		v1.GET("/health", h.HealthCheck)
	}
}

// CheckRequest represents a rate limit check request
type CheckRequest struct {
	ClientID string                 `json:"client_id" binding:"required"`
	PolicyID string                 `json:"policy_id" binding:"required"`
	Context  map[string]interface{} `json:"context,omitempty"`
}

// CheckRateLimit performs a single rate limit check
func (h *Handler) CheckRateLimit(c *gin.Context) {
	var req CheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "Invalid request body: " + err.Error(),
		})
		return
	}

	checkReq := &limiter.CheckRequest{
		ClientID: req.ClientID,
		PolicyID: req.PolicyID,
		Context:  req.Context,
	}

	resp, err := h.limiter.Check(c.Request.Context(), checkReq)
	if err != nil {
		h.logger.Error("Rate limit check failed",
			zap.String("client_id", req.ClientID),
			zap.String("policy_id", req.PolicyID),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to check rate limit",
		})
		return
	}

	// Set appropriate status code
	status := http.StatusOK
	if !resp.Allowed {
		status = http.StatusTooManyRequests
	}

	// Set headers
	c.Header("X-RateLimit-Limit", strconv.Itoa(resp.TokensCapacity))
	c.Header("X-RateLimit-Remaining", strconv.Itoa(resp.TokensRemaining))
	c.Header("X-RateLimit-Reset", strconv.FormatInt(resp.ResetAt, 10))
	c.Header("X-RateLimit-Reset-After", strconv.Itoa(int(time.Until(time.Unix(resp.ResetAt, 0)).Seconds())))
	if resp.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(resp.RetryAfter))
	}

	c.JSON(status, resp)
}

// BatchCheckRequest represents a batch check request
type BatchCheckRequest struct {
	ClientID string            `json:"client_id" binding:"required"`
	Checks   []CheckPolicyItem `json:"checks" binding:"required"`
}

type CheckPolicyItem struct {
	PolicyID string                 `json:"policy_id" binding:"required"`
	Context  map[string]interface{} `json:"context,omitempty"`
}

// BatchCheckResponse represents a batch check response
type BatchCheckResponse struct {
	ClientID string                     `json:"client_id"`
	Results  []*limiter.CheckResponse  `json:"results"`
}

// BatchCheckRateLimit performs multiple rate limit checks
func (h *Handler) BatchCheckRateLimit(c *gin.Context) {
	var req BatchCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "Invalid request body: " + err.Error(),
		})
		return
	}

	checks := make([]*limiter.CheckRequest, len(req.Checks))
	for i, check := range req.Checks {
		checks[i] = &limiter.CheckRequest{
			ClientID: req.ClientID,
			PolicyID: check.PolicyID,
			Context:  check.Context,
		}
	}

	results, err := h.limiter.BatchCheck(c.Request.Context(), req.ClientID, checks)
	if err != nil {
		h.logger.Error("Batch check failed",
			zap.String("client_id", req.ClientID),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to perform batch check",
		})
		return
	}

	c.JSON(http.StatusOK, BatchCheckResponse{
		ClientID: req.ClientID,
		Results:  results,
	})
}

// PolicyListRequest represents policy list query parameters
type PolicyListRequest struct {
	Page     int                       `form:"page" binding:"omitempty,min=1"`
	PageSize int                       `form:"page_size" binding:"omitempty,min=1,max=100"`
	Algorithm limiter.AlgorithmType     `form:"algorithm" binding:"omitempty,oneof=token_bucket sliding_window fixed_window"`
	Enabled  *bool                     `form:"enabled" binding:"omitempty"`
}

// PolicyListResponse represents a policy list response
type PolicyListResponse struct {
	Policies  []*limiter.Policy `json:"policies"`
	Total     int               `json:"total"`
	Page      int               `json:"page"`
	PageSize  int               `json:"page_size"`
}

// ListPolicies lists all rate limit policies
func (h *Handler) ListPolicies(c *gin.Context) {
	var req PolicyListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "Invalid query parameters: " + err.Error(),
		})
		return
	}

	// Set defaults
	if req.Page == 0 {
		req.Page = 1
	}
	if req.PageSize == 0 {
		req.PageSize = 20
	}

	filter := limiter.PolicyFilter{
		Algorithm: req.Algorithm,
		Enabled:   req.Enabled,
		Page:      req.Page,
		PageSize:  req.PageSize,
	}

	policies, err := h.limiter.ListPolicies(c.Request.Context(), filter)
	if err != nil {
		h.logger.Error("Failed to list policies", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to list policies",
		})
		return
	}

	// Get total count (simplified - should be implemented properly)
	total := len(policies)

	c.JSON(http.StatusOK, PolicyListResponse{
		Policies: policies,
		Total:    total,
		Page:     req.Page,
		PageSize: req.PageSize,
	})
}

// CreatePolicyRequest represents a policy creation request
type CreatePolicyRequest struct {
	PolicyID     string                 `json:"policy_id" binding:"required"`
	Name         string                 `json:"name" binding:"required"`
	Description  string                 `json:"description"`
	Algorithm    limiter.AlgorithmType  `json:"algorithm" binding:"required,oneof=token_bucket sliding_window fixed_window"`
	Capacity     int                    `json:"capacity" binding:"omitempty,min=1"`
	Rate         float64                `json:"rate" binding:"omitempty,min=0.000001"`
	BurstCapacity int                   `json:"burst_capacity" binding:"omitempty,min=0"`
	Limit        int                    `json:"limit" binding:"omitempty,min=1"`
	Window       int                    `json:"window" binding:"omitempty,min=1"`
	Priority     int                    `json:"priority" binding:"omitempty,min=0,max=100"`
	Enabled      bool                   `json:"enabled"`
	Metadata     map[string]interface{} `json:"metadata"`
}

// CreatePolicy creates a new rate limit policy
func (h *Handler) CreatePolicy(c *gin.Context) {
	var req CreatePolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "Invalid request body: " + err.Error(),
		})
		return
	}

	// Validate algorithm-specific fields
	if req.Algorithm == limiter.TokenBucket && (req.Capacity == 0 || req.Rate == 0) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "capacity and rate are required for token_bucket algorithm",
		})
		return
	}

	if (req.Algorithm == limiter.SlidingWindow || req.Algorithm == limiter.FixedWindow) &&
		(req.Limit == 0 || req.Window == 0) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "limit and window are required for this algorithm",
		})
		return
	}

	policy := &limiter.Policy{
		ID:            req.PolicyID,
		Name:          req.Name,
		Description:   req.Description,
		Algorithm:     req.Algorithm,
		Capacity:      req.Capacity,
		Rate:          req.Rate,
		BurstCapacity: req.BurstCapacity,
		Limit:         req.Limit,
		Window:        req.Window,
		Priority:      req.Priority,
		Enabled:       req.Enabled,
		Metadata:      req.Metadata,
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}

	if err := h.limiter.SetPolicy(c.Request.Context(), policy); err != nil {
		h.logger.Error("Failed to create policy",
			zap.String("policy_id", req.PolicyID),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to create policy",
		})
		return
	}

	c.JSON(http.StatusCreated, policy)
}

// GetPolicy retrieves a specific policy
func (h *Handler) GetPolicy(c *gin.Context) {
	policyID := c.Param("policy_id")

	policy, err := h.limiter.GetPolicy(c.Request.Context(), policyID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "not_found",
			"message": "Policy not found",
		})
		return
	}

	c.JSON(http.StatusOK, policy)
}

// UpdatePolicyRequest represents a policy update request
type UpdatePolicyRequest struct {
	Name         string                 `json:"name" binding:"required"`
	Description  string                 `json:"description"`
	Algorithm    limiter.AlgorithmType  `json:"algorithm" binding:"required,oneof=token_bucket sliding_window fixed_window"`
	Capacity     int                    `json:"capacity" binding:"omitempty,min=1"`
	Rate         float64                `json:"rate" binding:"omitempty,min=0.000001"`
	BurstCapacity int                   `json:"burst_capacity" binding:"omitempty,min=0"`
	Limit        int                    `json:"limit" binding:"omitempty,min=1"`
	Window       int                    `json:"window" binding:"omitempty,min=1"`
	Priority     int                    `json:"priority" binding:"omitempty,min=0,max=100"`
	Enabled      bool                   `json:"enabled"`
	Metadata     map[string]interface{} `json:"metadata"`
}

// UpdatePolicy updates an existing policy
func (h *Handler) UpdatePolicy(c *gin.Context) {
	policyID := c.Param("policy_id")

	// Get existing policy
	existing, err := h.limiter.GetPolicy(c.Request.Context(), policyID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "not_found",
			"message": "Policy not found",
		})
		return
	}

	var req UpdatePolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "Invalid request body: " + err.Error(),
		})
		return
	}

	// Update policy fields
	existing.Name = req.Name
	existing.Description = req.Description
	existing.Algorithm = req.Algorithm
	existing.Capacity = req.Capacity
	existing.Rate = req.Rate
	existing.BurstCapacity = req.BurstCapacity
	existing.Limit = req.Limit
	existing.Window = req.Window
	existing.Priority = req.Priority
	existing.Enabled = req.Enabled
	existing.Metadata = req.Metadata
	existing.UpdatedAt = time.Now()

	if err := h.limiter.SetPolicy(c.Request.Context(), existing); err != nil {
		h.logger.Error("Failed to update policy",
			zap.String("policy_id", policyID),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to update policy",
		})
		return
	}

	c.JSON(http.StatusOK, existing)
}

// DeletePolicy deletes a policy
func (h *Handler) DeletePolicy(c *gin.Context) {
	policyID := c.Param("policy_id")

	if err := h.limiter.DeletePolicy(c.Request.Context(), policyID); err != nil {
		h.logger.Error("Failed to delete policy",
			zap.String("policy_id", policyID),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to delete policy",
		})
		return
	}

	c.Status(http.StatusNoContent)
}

// ClientPoliciesResponse represents client policies response
type ClientPoliciesResponse struct {
	ClientID string                        `json:"client_id"`
	Policies []ClientPolicyAssignment      `json:"policies"`
}

type ClientPolicyAssignment struct {
	PolicyID string `json:"policy_id"`
	Priority int    `json:"priority"`
}

// GetClientPolicies retrieves policies for a client
func (h *Handler) GetClientPolicies(c *gin.Context) {
	clientID := c.Param("client_id")

	policies, err := h.limiter.GetClientPolicies(c.Request.Context(), clientID)
	if err != nil {
		h.logger.Error("Failed to get client policies",
			zap.String("client_id", clientID),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to get client policies",
		})
		return
	}

	assignments := make([]ClientPolicyAssignment, len(policies))
	for i, policy := range policies {
		assignments[i] = ClientPolicyAssignment{
			PolicyID: policy.ID,
			Priority: policy.Priority,
		}
	}

	c.JSON(http.StatusOK, ClientPoliciesResponse{
		ClientID: clientID,
		Policies: assignments,
	})
}

// AssignClientPoliciesRequest represents client policy assignment request
type AssignClientPoliciesRequest struct {
	PolicyIDs []string `json:"policy_ids" binding:"required"`
}

// AssignClientPolicies assigns policies to a client
func (h *Handler) AssignClientPolicies(c *gin.Context) {
	clientID := c.Param("client_id")

	var req AssignClientPoliciesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "Invalid request body: " + err.Error(),
		})
		return
	}

	if err := h.limiter.SetClientPolicies(c.Request.Context(), clientID, req.PolicyIDs); err != nil {
		h.logger.Error("Failed to assign client policies",
			zap.String("client_id", clientID),
			zap.Error(err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to assign client policies",
		})
		return
	}

	// Return updated policies
	policies, _ := h.limiter.GetClientPolicies(c.Request.Context(), clientID)
	assignments := make([]ClientPolicyAssignment, len(policies))
	for i, policy := range policies {
		assignments[i] = ClientPolicyAssignment{
			PolicyID: policy.ID,
			Priority: policy.Priority,
		}
	}

	c.JSON(http.StatusOK, ClientPoliciesResponse{
		ClientID: clientID,
		Policies: assignments,
	})
}

// StatusResponse represents system status
type StatusResponse struct {
	Status   string             `json:"status"`
	Version  string             `json:"version"`
	Redis    RedisStatus        `json:"redis"`
	Metrics  MetricsSummary     `json:"metrics"`
	Uptime   float64            `json:"uptime_seconds"`
}

type RedisStatus struct {
	Connected  bool    `json:"connected"`
	LatencyMs  float64 `json:"latency_ms"`
	ClusterSize int    `json:"cluster_size,omitempty"`
}

type MetricsSummary struct {
	TotalChecks int     `json:"total_checks"`
	AllowRate   float64 `json:"allow_rate"`
	P95LatencyMs float64 `json:"p95_latency_ms"`
}

// GetStatus returns system status
func (h *Handler) GetStatus(c *gin.Context) {
	// For now, return a simple status
	// In production, this would gather actual metrics
	status := StatusResponse{
		Status:  "healthy",
		Version: "1.0.0",
		Redis: RedisStatus{
			Connected: true,
			LatencyMs: 2.5,
		},
		Metrics: MetricsSummary{
			TotalChecks: 1234567,
			AllowRate:   0.95,
			P95LatencyMs: 5.2,
		},
		Uptime: 86400.0,
	}

	c.JSON(http.StatusOK, status)
}

// GetMetrics returns Prometheus metrics
func (h *Handler) GetMetrics(c *gin.Context) {
	// This would return actual Prometheus metrics
	// For now, return a placeholder
	c.Header("Content-Type", "text/plain")
	c.String(http.StatusOK, `# Prometheus metrics placeholder
rate_limit_requests_total{client_id="api_12345",policy_id="api_standard",decision="allowed"} 12345
rate_limit_decisions{client_id="api_12345",policy_id="api_standard",decision="allowed"} 12000
rate_limit_decisions{client_id="api_12345",policy_id="api_standard",decision="denied"} 345
`)
}

// HealthResponse represents health check response
type HealthResponse struct {
	Status string `json:"status"`
}

// HealthCheck performs a health check
func (h *Handler) HealthCheck(c *gin.Context) {
	// Simple health check
	c.JSON(http.StatusOK, HealthResponse{
		Status: "healthy",
	})
}
