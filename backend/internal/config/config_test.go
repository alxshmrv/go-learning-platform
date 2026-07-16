package config

import (
	"testing"
	"time"
)

func TestLoadAPI(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://platform_app:secret@postgres/platform")
	t.Setenv("OIDC_ISSUER_URL", "http://keycloak.localhost:18081/realms/platform")
	t.Setenv("S3_ENDPOINT", "http://minio:9000")
	t.Setenv("S3_ACCESS_KEY", "platform")
	t.Setenv("S3_SECRET_KEY", "local-secret")
	t.Setenv("JUDGE0_URL", "http://platform-judge0-server:2358")
	t.Setenv("JUDGE0_AUTH_TOKEN", "runner-secret")

	cfg, err := LoadAPI()
	if err != nil {
		t.Fatalf("LoadAPI() error = %v", err)
	}
	if cfg.HTTPAddr != ":5200" || cfg.OIDC.Audience != "platform-api" || cfg.Runner.LanguageID != 60 || cfg.Runner.LanguageName != "Go (1.26.5)" || cfg.Runner.Timeout != 20*time.Second || cfg.Runner.PollInterval != 100*time.Millisecond ||
		cfg.Runner.RateLimit.UserBurst != 12 || cfg.Runner.RateLimit.UserRefillInterval != 5*time.Second || cfg.Runner.RateLimit.IPBurst != 60 || cfg.Runner.RateLimit.IPRefillInterval != time.Second || cfg.Runner.RateLimit.MaxEntries != 10000 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadAPIRejectsMissingDependency(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("OIDC_ISSUER_URL", "http://keycloak.localhost:18081/realms/platform")
	t.Setenv("S3_ENDPOINT", "http://minio:9000")
	t.Setenv("S3_ACCESS_KEY", "platform")
	t.Setenv("S3_SECRET_KEY", "local-secret")
	t.Setenv("JUDGE0_URL", "http://platform-judge0-server:2358")
	t.Setenv("JUDGE0_AUTH_TOKEN", "runner-secret")

	if _, err := LoadAPI(); err == nil {
		t.Fatal("LoadAPI() error = nil, want missing DATABASE_URL error")
	}
}

func TestLoadAPIRejectsInvalidRunnerTiming(t *testing.T) {
	setValidAPIEnvironment(t)
	t.Setenv("JUDGE0_TIMEOUT", "100ms")
	t.Setenv("JUDGE0_POLL_INTERVAL", "100ms")

	if _, err := LoadAPI(); err == nil {
		t.Fatal("LoadAPI() error = nil, want invalid runner timing error")
	}
}

func TestLoadAPIRejectsInvalidPracticeRateLimit(t *testing.T) {
	setValidAPIEnvironment(t)
	t.Setenv("PRACTICE_RATE_USER_BURST", "0")

	if _, err := LoadAPI(); err == nil {
		t.Fatal("LoadAPI() error = nil, want invalid practice rate-limit error")
	}
}

func setValidAPIEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://platform_app:secret@postgres/platform")
	t.Setenv("OIDC_ISSUER_URL", "http://keycloak.localhost:18081/realms/platform")
	t.Setenv("S3_ENDPOINT", "http://minio:9000")
	t.Setenv("S3_ACCESS_KEY", "platform")
	t.Setenv("S3_SECRET_KEY", "local-secret")
	t.Setenv("JUDGE0_URL", "http://platform-judge0-server:2358")
	t.Setenv("JUDGE0_AUTH_TOKEN", "runner-secret")
}
