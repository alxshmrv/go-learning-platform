package identity

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testAudience = "platform-api"

type oidcFixture struct {
	issuer string
	mu     sync.RWMutex
	key    oidcSigningKey
}

type oidcSigningKey struct {
	privateKey *rsa.PrivateKey
	keyID      string
}

func TestOIDCVerifierMapsVerifiedClaims(t *testing.T) {
	fixture, closeServer := newOIDCFixture(t)
	defer closeServer()

	verifier, err := NewOIDCVerifier(t.Context(), fixture.issuer, testAudience)
	if err != nil {
		t.Fatalf("NewOIDCVerifier() error = %v", err)
	}
	token := fixture.sign(t, map[string]any{
		"iss":                fixture.issuer,
		"aud":                testAudience,
		"sub":                "student-sub",
		"name":               "Student User",
		"preferred_username": "student",
		"email":              "student@example.test",
		"realm_access":       map[string]any{"roles": []string{"student", "offline_access"}},
		"iat":                time.Now().Add(-time.Minute).Unix(),
		"exp":                time.Now().Add(time.Hour).Unix(),
	})

	identity, err := verifier.Verify(t.Context(), token)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if identity.Subject != "student-sub" || identity.DisplayName != "Student User" ||
		identity.PreferredUsername != "student" || identity.Email != "student@example.test" {
		t.Fatalf("identity = %+v", identity)
	}
	if strings.Join(identity.Roles, ",") != "student,offline_access" {
		t.Fatalf("roles = %v", identity.Roles)
	}
}

func TestOIDCVerifierRejectsInvalidTokens(t *testing.T) {
	fixture, closeServer := newOIDCFixture(t)
	defer closeServer()
	verifier, err := NewOIDCVerifier(t.Context(), fixture.issuer, testAudience)
	if err != nil {
		t.Fatalf("NewOIDCVerifier() error = %v", err)
	}

	now := time.Now()
	baseClaims := map[string]any{
		"iss": fixture.issuer,
		"aud": testAudience,
		"sub": "student-sub",
		"iat": now.Add(-time.Minute).Unix(),
		"exp": now.Add(time.Hour).Unix(),
	}
	tests := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{name: "wrong_issuer", mutate: func(claims map[string]any) { claims["iss"] = "https://other.example.test" }},
		{name: "wrong_audience", mutate: func(claims map[string]any) { claims["aud"] = "other-api" }},
		{name: "expired", mutate: func(claims map[string]any) { claims["exp"] = now.Add(-time.Minute).Unix() }},
		{name: "not_yet_valid", mutate: func(claims map[string]any) { claims["nbf"] = now.Add(10 * time.Minute).Unix() }},
		{name: "missing_subject", mutate: func(claims map[string]any) { delete(claims, "sub") }},
		{name: "malformed_roles", mutate: func(claims map[string]any) {
			claims["realm_access"] = map[string]any{"roles": "student"}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := cloneClaims(baseClaims)
			tt.mutate(claims)
			if _, verifyErr := verifier.Verify(t.Context(), fixture.sign(t, claims)); verifyErr == nil {
				t.Fatal("Verify() error = nil")
			}
		})
	}
}

func TestOIDCVerifierRefreshesJWKSAfterKeyRotation(t *testing.T) {
	fixture, closeServer := newOIDCFixture(t)
	defer closeServer()
	verifier, err := NewOIDCVerifier(t.Context(), fixture.issuer, testAudience)
	if err != nil {
		t.Fatalf("NewOIDCVerifier() error = %v", err)
	}

	claims := map[string]any{
		"iss": fixture.issuer,
		"aud": testAudience,
		"sub": "student-sub",
		"iat": time.Now().Add(-time.Minute).Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
	}
	if _, err := verifier.Verify(t.Context(), fixture.sign(t, claims)); err != nil {
		t.Fatalf("Verify() before rotation error = %v", err)
	}

	fixture.rotate(t)
	if _, err := verifier.Verify(t.Context(), fixture.sign(t, claims)); err != nil {
		t.Fatalf("Verify() after rotation error = %v", err)
	}
}

func TestNewOIDCVerifierHonorsDiscoveryCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewOIDCVerifier(ctx, server.URL, testAudience)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("NewOIDCVerifier() error = %v, want context cancellation", err)
	}
}

func newOIDCFixture(t *testing.T) (*oidcFixture, func()) {
	t.Helper()
	fixture := &oidcFixture{key: newOIDCSigningKey(t, "test-key")}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/.well-known/openid-configuration":
			writeJSON(t, writer, map[string]any{
				"issuer":                                fixture.issuer,
				"authorization_endpoint":                fixture.issuer + "/authorize",
				"token_endpoint":                        fixture.issuer + "/token",
				"jwks_uri":                              fixture.issuer + "/keys",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/keys":
			key := fixture.signingKey()
			writeJSON(t, writer, map[string]any{"keys": []map[string]any{{
				"kty": "RSA",
				"kid": key.keyID,
				"use": "sig",
				"alg": "RS256",
				"n":   base64.RawURLEncoding.EncodeToString(key.privateKey.PublicKey.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.privateKey.PublicKey.E)).Bytes()),
			}}})
		default:
			http.NotFound(writer, request)
		}
	}))
	fixture.issuer = server.URL
	return fixture, server.Close
}

func (fixture *oidcFixture) sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	key := fixture.signingKey()
	header := encodeJSON(t, map[string]any{"alg": "RS256", "kid": key.keyID, "typ": "JWT"})
	payload := encodeJSON(t, claims)
	signingInput := header + "." + payload
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func (fixture *oidcFixture) rotate(t *testing.T) {
	t.Helper()
	key := newOIDCSigningKey(t, "rotated-key")
	fixture.mu.Lock()
	fixture.key = key
	fixture.mu.Unlock()
}

func (fixture *oidcFixture) signingKey() oidcSigningKey {
	fixture.mu.RLock()
	defer fixture.mu.RUnlock()
	return fixture.key
}

func newOIDCSigningKey(t *testing.T, keyID string) oidcSigningKey {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return oidcSigningKey{privateKey: privateKey, keyID: keyID}
}

func encodeJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

func writeJSON(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func cloneClaims(source map[string]any) map[string]any {
	result := make(map[string]any, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
