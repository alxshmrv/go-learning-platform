// Package ratelimit provides a bounded, process-local admission guard for
// expensive authenticated operations. It owns no goroutines; stale state is
// removed opportunistically by callers.
package ratelimit

import (
	"errors"
	"math"
	"strings"
	"sync"
	"time"
)

type Policy struct {
	Burst          int
	RefillInterval time.Duration
}

type Config struct {
	User       Policy
	IP         Policy
	MaxEntries int
	Now        func() time.Time
}

type bucket struct {
	tokens   float64
	updated  time.Time
	lastSeen time.Time
}

// Limiter atomically admits an operation only when both its user and IP
// buckets have capacity. Its memory use is bounded independently per scope.
type Limiter struct {
	mu              sync.Mutex
	userPolicy      Policy
	ipPolicy        Policy
	maxEntries      int
	now             func() time.Time
	idleTTL         time.Duration
	cleanupInterval time.Duration
	lastCleanup     time.Time
	users           map[string]*bucket
	ips             map[string]*bucket
}

func New(cfg Config) (*Limiter, error) {
	if cfg.User.Burst <= 0 || cfg.User.RefillInterval <= 0 || cfg.IP.Burst <= 0 || cfg.IP.RefillInterval <= 0 || cfg.MaxEntries <= 0 {
		return nil, errors.New("rate-limit policies and max entries must be positive")
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	idleTTL := max(
		time.Duration(cfg.User.Burst)*cfg.User.RefillInterval,
		time.Duration(cfg.IP.Burst)*cfg.IP.RefillInterval,
	) * 2
	if idleTTL < 10*time.Minute {
		idleTTL = 10 * time.Minute
	}
	return &Limiter{
		userPolicy:      cfg.User,
		ipPolicy:        cfg.IP,
		maxEntries:      cfg.MaxEntries,
		now:             now,
		idleTTL:         idleTTL,
		cleanupInterval: min(idleTTL/2, time.Minute),
		users:           make(map[string]*bucket),
		ips:             make(map[string]*bucket),
	}, nil
}

// Allow returns whether both scopes admitted the operation and, when denied,
// how long the caller should wait before the limiting bucket has one token.
func (limiter *Limiter) Allow(subject, ip string) (bool, time.Duration) {
	subject = strings.TrimSpace(subject)
	ip = strings.TrimSpace(ip)
	if subject == "" || ip == "" {
		return false, max(limiter.userPolicy.RefillInterval, limiter.ipPolicy.RefillInterval)
	}

	now := limiter.now()
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	limiter.cleanup(now)
	if (limiter.users[subject] == nil && len(limiter.users) >= limiter.maxEntries) ||
		(limiter.ips[ip] == nil && len(limiter.ips) >= limiter.maxEntries) {
		return false, max(limiter.userPolicy.RefillInterval, limiter.ipPolicy.RefillInterval)
	}
	userBucket := limiter.getBucket(limiter.users, subject, limiter.userPolicy, now)
	ipBucket := limiter.getBucket(limiter.ips, ip, limiter.ipPolicy, now)
	userRetry := refill(userBucket, limiter.userPolicy, now)
	ipRetry := refill(ipBucket, limiter.ipPolicy, now)
	if userRetry > 0 || ipRetry > 0 {
		return false, max(userRetry, ipRetry)
	}
	userBucket.tokens--
	ipBucket.tokens--
	return true, 0
}

func (limiter *Limiter) getBucket(buckets map[string]*bucket, key string, policy Policy, now time.Time) *bucket {
	if current := buckets[key]; current != nil {
		current.lastSeen = now
		return current
	}
	created := &bucket{tokens: float64(policy.Burst), updated: now, lastSeen: now}
	buckets[key] = created
	return created
}

func refill(current *bucket, policy Policy, now time.Time) time.Duration {
	elapsed := now.Sub(current.updated)
	if elapsed > 0 {
		current.tokens = min(float64(policy.Burst), current.tokens+float64(elapsed)/float64(policy.RefillInterval))
		current.updated = now
	}
	if current.tokens >= 1 {
		return 0
	}
	retry := time.Duration(math.Ceil((1 - current.tokens) * float64(policy.RefillInterval)))
	if retry <= 0 {
		return time.Nanosecond
	}
	return retry
}

func (limiter *Limiter) cleanup(now time.Time) {
	if !limiter.lastCleanup.IsZero() && now.Sub(limiter.lastCleanup) < limiter.cleanupInterval {
		return
	}
	cutoff := now.Add(-limiter.idleTTL)
	removeIdle(limiter.users, cutoff)
	removeIdle(limiter.ips, cutoff)
	limiter.lastCleanup = now
}

func removeIdle(buckets map[string]*bucket, cutoff time.Time) {
	for key, current := range buckets {
		if current.lastSeen.Before(cutoff) {
			delete(buckets, key)
		}
	}
}
