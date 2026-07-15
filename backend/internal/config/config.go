// Package config owns typed process configuration loaded at the composition root.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// API contains every external dependency required by the API process.
type API struct {
	HTTPAddr    string
	DatabaseURL string
	OIDC        OIDC
	ObjectStore ObjectStore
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
	}

	missing := make([]string, 0, 6)
	for key, value := range map[string]string{
		"DATABASE_URL":    cfg.DatabaseURL,
		"OIDC_ISSUER_URL": cfg.OIDC.IssuerURL,
		"S3_ENDPOINT":     cfg.ObjectStore.Endpoint,
		"S3_ACCESS_KEY":   cfg.ObjectStore.AccessKey,
		"S3_SECRET_KEY":   cfg.ObjectStore.SecretKey,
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
	if strings.TrimSpace(cfg.OIDC.Audience) == "" || strings.TrimSpace(cfg.ObjectStore.Bucket) == "" {
		return API{}, errors.New("OIDC_AUDIENCE and S3_BUCKET must not be blank")
	}

	return cfg, nil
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
