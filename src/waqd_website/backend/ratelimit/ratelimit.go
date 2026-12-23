// Package ratelimit provides Redis-backed rate limiting middleware for Echo.
package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

// Config holds rate limiter settings.
type Config struct {
	RedisAddr     string        // e.g. "localhost:6379" or "waqd-redis-staging:6379"
	RedisDB       int           // Redis database number
	KeyPrefix     string        // Prefix for rate limit keys
	DefaultLimit  int           // Default requests per window
	DefaultWindow time.Duration // Default time window
}

// Limiter is a Redis-backed rate limiter.
type Limiter struct {
	redis     *redis.Client
	keyPrefix string
	limit     int
	window    time.Duration
	ctx       context.Context
}

// NewLimiter creates a rate limiter connected to Redis.
func NewLimiter(config Config) (*Limiter, error) {
	redisClient := redis.NewClient(&redis.Options{
		Addr:     config.RedisAddr,
		DB:       config.RedisDB,
		Password: "",
	})

	ctx := context.Background()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping failed: %w", err)
	}

	prefix := config.KeyPrefix
	if prefix == "" {
		prefix = "waqd:ratelimit:"
	}

	limit := config.DefaultLimit
	if limit == 0 {
		limit = 10
	}

	window := config.DefaultWindow
	if window == 0 {
		window = time.Minute
	}

	return &Limiter{
		redis:     redisClient,
		keyPrefix: prefix,
		limit:     limit,
		window:    window,
		ctx:       ctx,
	}, nil
}

// Close closes the Redis connection.
func (limiter *Limiter) Close() error {
	return limiter.redis.Close()
}

// Middleware returns an Echo middleware that rate limits requests.
// The rate limit key is based on the client IP and the request path.
func (limiter *Limiter) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			clientIP := c.RealIP()
			path := c.Request().URL.Path

			key := fmt.Sprintf("%s%s:%s", limiter.keyPrefix, clientIP, path)

			count, err := limiter.redis.Incr(limiter.ctx, key).Result()
			if err != nil {
				// Redis error — allow the request (fail open)
				return next(c)
			}

			if count == 1 {
				// First request in window — set expiry
				limiter.redis.Expire(limiter.ctx, key, limiter.window)
			}

			if count > int64(limiter.limit) {
				ttl := limiter.redis.TTL(limiter.ctx, key).Val()
				c.Response().Header().Set("Retry-After", fmt.Sprintf("%.0f", ttl.Seconds()))
				return echo.NewHTTPError(http.StatusTooManyRequests, "Rate limit exceeded")
			}

			return next(c)
		}
	}
}

// MiddlewareWithLimit returns an Echo middleware with a custom limit and window.
func (limiter *Limiter) MiddlewareWithLimit(limit int, window time.Duration) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			clientIP := c.RealIP()
			path := c.Request().URL.Path

			key := fmt.Sprintf("%s%s:%s", limiter.keyPrefix, clientIP, path)

			count, err := limiter.redis.Incr(limiter.ctx, key).Result()
			if err != nil {
				return next(c)
			}

			if count == 1 {
				limiter.redis.Expire(limiter.ctx, key, window)
			}

			if count > int64(limit) {
				ttl := limiter.redis.TTL(limiter.ctx, key).Val()
				c.Response().Header().Set("Retry-After", fmt.Sprintf("%.0f", ttl.Seconds()))
				return echo.NewHTTPError(http.StatusTooManyRequests, "Rate limit exceeded")
			}

			return next(c)
		}
	}
}
