package config

import "testing"

func TestLoadAPI(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://platform_app:secret@postgres/platform")
	t.Setenv("OIDC_ISSUER_URL", "http://keycloak.localhost:18081/realms/platform")
	t.Setenv("S3_ENDPOINT", "http://minio:9000")
	t.Setenv("S3_ACCESS_KEY", "platform")
	t.Setenv("S3_SECRET_KEY", "local-secret")

	cfg, err := LoadAPI()
	if err != nil {
		t.Fatalf("LoadAPI() error = %v", err)
	}
	if cfg.HTTPAddr != ":5200" || cfg.OIDC.Audience != "platform-api" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadAPIRejectsMissingDependency(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("OIDC_ISSUER_URL", "http://keycloak.localhost:18081/realms/platform")
	t.Setenv("S3_ENDPOINT", "http://minio:9000")
	t.Setenv("S3_ACCESS_KEY", "platform")
	t.Setenv("S3_SECRET_KEY", "local-secret")

	if _, err := LoadAPI(); err == nil {
		t.Fatal("LoadAPI() error = nil, want missing DATABASE_URL error")
	}
}
