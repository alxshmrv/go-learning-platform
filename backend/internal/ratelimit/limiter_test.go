package ratelimit

import (
	"testing"
	"time"
)

func TestLimiterRequiresCapacityForBothUserAndIP(t *testing.T) {
	now := time.Date(2026, time.July, 16, 12, 0, 0, 0, time.UTC)
	userLimited := newTestLimiter(t, Config{
		User:       Policy{Burst: 2, RefillInterval: time.Minute},
		IP:         Policy{Burst: 10, RefillInterval: time.Minute},
		MaxEntries: 100,
		Now:        func() time.Time { return now },
	})
	if allowed, _ := userLimited.Allow("student-1", "192.0.2.10"); !allowed {
		t.Fatal("first user request was denied")
	}
	if allowed, _ := userLimited.Allow("student-1", "192.0.2.10"); !allowed {
		t.Fatal("second user request was denied")
	}
	if allowed, retry := userLimited.Allow("student-1", "192.0.2.11"); allowed || retry != time.Minute {
		t.Fatalf("third user request = (%v, %s), want denied for one minute", allowed, retry)
	}
	if allowed, _ := userLimited.Allow("student-2", "192.0.2.10"); !allowed {
		t.Fatal("independent user request was denied")
	}

	ipLimited := newTestLimiter(t, Config{
		User:       Policy{Burst: 10, RefillInterval: time.Minute},
		IP:         Policy{Burst: 2, RefillInterval: time.Minute},
		MaxEntries: 100,
		Now:        func() time.Time { return now },
	})
	if allowed, _ := ipLimited.Allow("student-1", "198.51.100.7"); !allowed {
		t.Fatal("first IP request was denied")
	}
	if allowed, _ := ipLimited.Allow("student-2", "198.51.100.7"); !allowed {
		t.Fatal("second IP request was denied")
	}
	if allowed, retry := ipLimited.Allow("student-3", "198.51.100.7"); allowed || retry != time.Minute {
		t.Fatalf("third IP request = (%v, %s), want denied for one minute", allowed, retry)
	}
}

func TestLimiterRefillsAndBoundsScopeState(t *testing.T) {
	now := time.Date(2026, time.July, 16, 12, 0, 0, 0, time.UTC)
	limiter := newTestLimiter(t, Config{
		User:       Policy{Burst: 1, RefillInterval: 5 * time.Second},
		IP:         Policy{Burst: 10, RefillInterval: time.Second},
		MaxEntries: 2,
		Now:        func() time.Time { return now },
	})

	if allowed, _ := limiter.Allow("student-1", "192.0.2.1"); !allowed {
		t.Fatal("first request was denied")
	}
	if allowed, retry := limiter.Allow("student-1", "192.0.2.1"); allowed || retry != 5*time.Second {
		t.Fatalf("exhausted request = (%v, %s)", allowed, retry)
	}
	now = now.Add(5 * time.Second)
	if allowed, _ := limiter.Allow("student-1", "192.0.2.1"); !allowed {
		t.Fatal("refilled request was denied")
	}

	_, _ = limiter.Allow("student-2", "192.0.2.2")
	if allowed, retry := limiter.Allow("student-3", "192.0.2.3"); allowed || retry <= 0 {
		t.Fatalf("new key beyond capacity = (%v, %s), want fail-closed denial", allowed, retry)
	}
	if len(limiter.users) > 2 || len(limiter.ips) > 2 {
		t.Fatalf("bounded maps = users %d, ips %d", len(limiter.users), len(limiter.ips))
	}
	if allowed, retry := limiter.Allow("student-1", "192.0.2.1"); allowed || retry != 5*time.Second {
		t.Fatalf("existing exhausted key after capacity denial = (%v, %s), want unchanged bucket", allowed, retry)
	}
}

func TestLimiterFailsClosedWithoutBothStableKeys(t *testing.T) {
	limiter := newTestLimiter(t, Config{
		User:       Policy{Burst: 1, RefillInterval: time.Second},
		IP:         Policy{Burst: 1, RefillInterval: time.Second},
		MaxEntries: 10,
	})
	for _, input := range [][2]string{{"", "192.0.2.1"}, {"student-1", ""}} {
		if allowed, retry := limiter.Allow(input[0], input[1]); allowed || retry <= 0 {
			t.Fatalf("Allow(%q, %q) = (%v, %s), want denied", input[0], input[1], allowed, retry)
		}
	}
}

func newTestLimiter(t *testing.T, cfg Config) *Limiter {
	t.Helper()
	limiter, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return limiter
}
