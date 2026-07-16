package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type PracticeRateLimiter interface {
	Allow(subject, ip string) (allowed bool, retryAfter time.Duration)
}

func limitPracticeRuns(limiter PracticeRateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if limiter == nil {
			writeCodedProblem(w, http.StatusServiceUnavailable, "Runner Unavailable", "Code execution is temporarily unavailable.", "runner_unavailable")
			return
		}
		allowed, retryAfter := limiter.Allow(identityFrom(request.Context()).Subject, directPeerIP(request.RemoteAddr))
		if !allowed {
			w.Header().Set("Retry-After", strconv.FormatInt(retryAfterSeconds(retryAfter), 10))
			writeCodedProblem(w, http.StatusTooManyRequests, "Too Many Requests", "Too many code runs. Retry later.", "practice_rate_limited")
			return
		}
		next.ServeHTTP(w, request)
	})
}

func directPeerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	return address.Unmap().String()
}

func retryAfterSeconds(retryAfter time.Duration) int64 {
	if retryAfter <= 0 {
		return 1
	}
	seconds := int64((retryAfter + time.Second - 1) / time.Second)
	return max(seconds, 1)
}
