package middleware

import (
	"context"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/company/rate-limiter/pkg/limiter"
	"go.uber.org/zap"
)

const (
	// gRPC metadata keys
	GRPCMetadataClientID  = "x-client-id"
	GRPCMetadataPolicyID  = "x-rate-limit-policy"
	GRPCMetadataAPIKey    = "x-api-key"
	GRPCMetadataUserID    = "x-user-id"
	GRPCMetadataRetryAfter = "x-retry-after"

	// gRPC trailer keys
	GRPCTrailerRateLimitLimit      = "x-ratelimit-limit"
	GRPCTrailerRateLimitRemaining  = "x-ratelimit-remaining"
	GRPCTrailerRateLimitReset      = "x-ratelimit-reset"
	GRPCTrailerRateLimitResetAfter = "x-ratelimit-reset-after"
)

// GRPCConfig configures the gRPC rate limiting interceptor
type GRPCConfig struct {
	// ClientIDExtractor extracts the client ID from gRPC metadata
	ClientIDExtractor func(context.Context) string
	// PolicyIDExtractor extracts the policy ID from gRPC metadata
	PolicyIDExtractor func(context.Context) string
	// DefaultPolicyID is the fallback policy ID
	DefaultPolicyID string
	// Logger for interceptor logging
	Logger *zap.Logger
	// ExposeMetrics sends rate limit info in trailers
	ExposeMetrics bool
}

// GRPCInterceptor is the gRPC rate limiting interceptor
type GRPCInterceptor struct {
	limiter limiter.Limiter
	config  *GRPCConfig
	logger  *zap.Logger
}

// NewGRPC creates a new gRPC rate limiting interceptor
func NewGRPC(limiter limiter.Limiter, config *GRPCConfig) *GRPCInterceptor {
	if config == nil {
		config = &GRPCConfig{}
	}

	if config.DefaultPolicyID == "" {
		config.DefaultPolicyID = DefaultPolicyID
	}

	logger := config.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	gi := &GRPCInterceptor{
		limiter: limiter,
		config:  config,
		logger:  logger.With(zap.String("component", "grpc_interceptor")),
	}

	// Set default extractors if not provided
	if config.ClientIDExtractor == nil {
		config.ClientIDExtractor = gi.defaultClientIDExtractor
	}

	if config.PolicyIDExtractor == nil {
		config.PolicyIDExtractor = gi.defaultPolicyIDExtractor
	}

	return gi
}

// UnaryInterceptor returns a unary interceptor for rate limiting
func (gi *GRPCInterceptor) UnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		// Extract client ID
		clientID := gi.config.ClientIDExtractor(ctx)
		if clientID == "" {
			gi.logger.Warn("Failed to extract client ID from gRPC metadata")
			return nil, status.Error(codes.Internal, "failed to identify client")
		}

		// Extract policy ID
		policyID := gi.config.PolicyIDExtractor(ctx)
		if policyID == "" {
			policyID = gi.config.DefaultPolicyID
		}

		// Perform rate limit check
		checkReq := &limiter.CheckRequest{
			ClientID: clientID,
			PolicyID: policyID,
			Context: map[string]interface{}{
				"method": info.FullMethod,
			},
		}

		resp, err := gi.limiter.Check(ctx, checkReq)
		if err != nil {
			gi.logger.Error("Rate limit check failed",
				zap.String("client_id", clientID),
				zap.String("policy_id", policyID),
				zap.String("method", info.FullMethod),
				zap.Error(err),
			)
			return nil, status.Error(codes.Internal, "rate limit check failed")
		}

		// Check if request is allowed
		if !resp.Allowed {
			gi.logger.Debug("gRPC request rate limited",
				zap.String("client_id", clientID),
				zap.String("policy_id", policyID),
				zap.String("method", info.FullMethod),
				zap.Int("retry_after", resp.RetryAfter),
			)

			// Create error with retry-after info in metadata
			st := status.New(codes.ResourceExhausted, "rate limit exceeded")
			md := metadata.Pairs(GRPCMetadataRetryAfter, strconv.Itoa(resp.RetryAfter))
			st, _ = st.WithDetails(md)
			return nil, st.Err()
		}

		// Call handler
		h, err := handler(ctx, req)

		// Add rate limit info to trailers if enabled
		if gi.config.ExposeMetrics {
			trailer := metadata.Pairs(
				GRPCTrailerRateLimitLimit, strconv.Itoa(resp.TokensCapacity),
				GRPCTrailerRateLimitRemaining, strconv.Itoa(resp.TokensRemaining),
				GRPCTrailerRateLimitReset, strconv.FormatInt(resp.ResetAt, 10),
				GRPCTrailerRateLimitResetAfter, strconv.Itoa(resp.RetryAfter),
			)
			grpc.SetTrailer(ctx, trailer)
		}

		return h, err
	}
}

// StreamInterceptor returns a stream interceptor for rate limiting
func (gi *GRPCInterceptor) StreamInterceptor() grpc.StreamServerInterceptor {
	return func(
		srv interface{},
		stream grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		ctx := stream.Context()

		// Extract client ID
		clientID := gi.config.ClientIDExtractor(ctx)
		if clientID == "" {
			gi.logger.Warn("Failed to extract client ID from gRPC metadata")
			return status.Error(codes.Internal, "failed to identify client")
		}

		// Extract policy ID
		policyID := gi.config.PolicyIDExtractor(ctx)
		if policyID == "" {
			policyID = gi.config.DefaultPolicyID
		}

		// Perform rate limit check
		checkReq := &limiter.CheckRequest{
			ClientID: clientID,
			PolicyID: policyID,
			Context: map[string]interface{}{
				"method": info.FullMethod,
			},
		}

		resp, err := gi.limiter.Check(ctx, checkReq)
		if err != nil {
			gi.logger.Error("Rate limit check failed",
				zap.String("client_id", clientID),
				zap.String("policy_id", policyID),
				zap.String("method", info.FullMethod),
				zap.Error(err),
			)
			return status.Error(codes.Internal, "rate limit check failed")
		}

		// Check if request is allowed
		if !resp.Allowed {
			gi.logger.Debug("gRPC stream rate limited",
				zap.String("client_id", clientID),
				zap.String("policy_id", policyID),
				zap.String("method", info.FullMethod),
				zap.Int("retry_after", resp.RetryAfter),
			)

			st := status.New(codes.ResourceExhausted, "rate limit exceeded")
			md := metadata.Pairs(GRPCMetadataRetryAfter, strconv.Itoa(resp.RetryAfter))
			st, _ = st.WithDetails(md)
			return st.Err()
		}

		// Call handler
		return handler(srv, stream)
	}
}

// defaultClientIDExtractor extracts client ID from gRPC metadata
func (gi *GRPCInterceptor) defaultClientIDExtractor(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}

	// Check for client-id header
	if values := md[GRPCMetadataClientID]; len(values) > 0 {
		return "client:" + values[0]
	}

	// Check for api-key header
	if values := md[GRPCMetadataAPIKey]; len(values) > 0 {
		return "api:" + values[0]
	}

	// Check for user-id header
	if values := md[GRPCMetadataUserID]; len(values) > 0 {
		return "user:" + values[0]
	}

	return ""
}

// defaultPolicyIDExtractor extracts policy ID from gRPC metadata
func (gi *GRPCInterceptor) defaultPolicyIDExtractor(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}

	// Check for policy header
	if values := md[GRPCMetadataPolicyID]; len(values) > 0 {
		return values[0]
	}

	return gi.config.DefaultPolicyID
}

// GRPC extractors

// ByGRPCClientID extracts client ID from x-client-id metadata
func ByGRPCClientID(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	if values := md[GRPCMetadataClientID]; len(values) > 0 {
		return "client:" + values[0]
	}
	return ""
}

// ByGRPCAPIKey extracts client ID from x-api-key metadata
func ByGRPCAPIKey(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	if values := md[GRPCMetadataAPIKey]; len(values) > 0 {
		return "api:" + values[0]
	}
	return ""
}

// ByGRPCUserID extracts client ID from x-user-id metadata
func ByGRPCUserID(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	if values := md[GRPCMetadataUserID]; len(values) > 0 {
		return "user:" + values[0]
	}
	return ""
}

// GRPCCombinedExtractor combines multiple gRPC extractors
func GRPCCombinedExtractor(extractors ...func(context.Context) string) func(context.Context) string {
	return func(ctx context.Context) string {
		for _, extractor := range extractors {
			if id := extractor(ctx); id != "" {
				return id
			}
		}
		return ""
	}
}
