// Package config owns typed process configuration loaded at the composition root.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// API contains every external dependency required by the API process.
type API struct {
	HTTPAddr    string
	DatabaseURL string
	OIDC        OIDC
	ObjectStore ObjectStore
	Runner      Runner
}

type OIDC struct {
	IssuerURL string
	Audience  string
}

type ObjectStore struct {
	Endpoint  string
	Region    string
	AccessKey string
	SecretKey string
	Bucket    string
}

type Runner struct {
	URL          string
	AuthToken    string
	LanguageID   int
	LanguageName string
	Timeout      time.Duration
	PollInterval time.Duration
	RateLimit    RateLimit
}

type RateLimit struct {
	UserBurst          int
	UserRefillInterval time.Duration
	IPBurst            int
	IPRefillInterval   time.Duration
	MaxEntries         int
}

// LoadAPI validates environment configuration before any server is started.
func LoadAPI() (API, error) {
	cfg := API{
		HTTPAddr:    valueOrDefault("HTTP_ADDR", ":5200"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		OIDC: OIDC{
			IssuerURL: os.Getenv("OIDC_ISSUER_URL"),
			Audience:  valueOrDefault("OIDC_AUDIENCE", "platform-api"),
		},
		ObjectStore: ObjectStore{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			Region:    valueOrDefault("S3_REGION", "us-east-1"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
			Bucket:    valueOrDefault("S3_BUCKET", "platform-private"),
		},
		Runner: Runner{
			URL:          os.Getenv("JUDGE0_URL"),
			AuthToken:    os.Getenv("JUDGE0_AUTH_TOKEN"),
			LanguageName: valueOrDefault("JUDGE0_LANGUAGE_NAME", "Go (1.26.5)"),
		},
	}
	var err error
	cfg.Runner.LanguageID, err = intValueOrDefault("JUDGE0_LANGUAGE_ID", 60)
	if err != nil {
		return API{}, err
	}
	cfg.Runner.Timeout, err = durationValueOrDefault("JUDGE0_TIMEOUT", 20*time.Second)
	if err != nil {
		return API{}, err
	}
	cfg.Runner.PollInterval, err = durationValueOrDefault("JUDGE0_POLL_INTERVAL", 100*time.Millisecond)
	if err != nil {
		return API{}, err
	}
	cfg.Runner.RateLimit.UserBurst, err = intValueOrDefault("PRACTICE_RATE_USER_BURST", 12)
	if err != nil {
		return API{}, err
	}
	cfg.Runner.RateLimit.UserRefillInterval, err = durationValueOrDefault("PRACTICE_RATE_USER_REFILL_INTERVAL", 5*time.Second)
	if err != nil {
		return API{}, err
	}
	cfg.Runner.RateLimit.IPBurst, err = intValueOrDefault("PRACTICE_RATE_IP_BURST", 60)
	if err != nil {
		return API{}, err
	}
	cfg.Runner.RateLimit.IPRefillInterval, err = durationValueOrDefault("PRACTICE_RATE_IP_REFILL_INTERVAL", time.Second)
	if err != nil {
		return API{}, err
	}
	cfg.Runner.RateLimit.MaxEntries, err = intValueOrDefault("PRACTICE_RATE_MAX_ENTRIES", 10000)
	if err != nil {
		return API{}, err
	}

	missing := make([]string, 0, 8)
	for key, value := range map[string]string{
		"DATABASE_URL":      cfg.DatabaseURL,
		"OIDC_ISSUER_URL":   cfg.OIDC.IssuerURL,
		"S3_ENDPOINT":       cfg.ObjectStore.Endpoint,
		"S3_ACCESS_KEY":     cfg.ObjectStore.AccessKey,
		"S3_SECRET_KEY":     cfg.ObjectStore.SecretKey,
		"JUDGE0_URL":        cfg.Runner.URL,
		"JUDGE0_AUTH_TOKEN": cfg.Runner.AuthToken,
	} {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return API{}, fmt.Errorf("required environment is missing: %s", strings.Join(missing, ", "))
	}

	if err := validateHTTPURL("OIDC_ISSUER_URL", cfg.OIDC.IssuerURL); err != nil {
		return API{}, err
	}
	if err := validateHTTPURL("S3_ENDPOINT", cfg.ObjectStore.Endpoint); err != nil {
		return API{}, err
	}
	if err := validateHTTPURL("JUDGE0_URL", cfg.Runner.URL); err != nil {
		return API{}, err
	}
	if strings.TrimSpace(cfg.OIDC.Audience) == "" || strings.TrimSpace(cfg.ObjectStore.Bucket) == "" {
		return API{}, errors.New("OIDC_AUDIENCE and S3_BUCKET must not be blank")
	}
	if cfg.Runner.LanguageID <= 0 || strings.TrimSpace(cfg.Runner.LanguageName) == "" || cfg.Runner.Timeout <= 0 || cfg.Runner.PollInterval <= 0 || cfg.Runner.PollInterval >= cfg.Runner.Timeout {
		return API{}, errors.New("Judge0 language ID and timing configuration are invalid")
	}
	if cfg.Runner.RateLimit.UserBurst <= 0 || cfg.Runner.RateLimit.UserRefillInterval <= 0 || cfg.Runner.RateLimit.IPBurst <= 0 || cfg.Runner.RateLimit.IPRefillInterval <= 0 || cfg.Runner.RateLimit.MaxEntries <= 0 {
		return API{}, errors.New("practice rate-limit configuration is invalid")
	}

	return cfg, nil
}

func intValueOrDefault(key string, fallback int) (int, error) {
	value := valueOrDefault(key, strconv.Itoa(fallback))
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}

func durationValueOrDefault(key string, fallback time.Duration) (time.Duration, error) {
	value := valueOrDefault(key, fallback.String())
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration: %w", key, err)
	}
	return parsed, nil
}

func valueOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func validateHTTPURL(key, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("%s must be an absolute HTTP(S) URL", key)
	}
	return nil
}
