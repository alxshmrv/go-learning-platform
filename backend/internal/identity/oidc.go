// Package identity adapts the external OpenID Connect provider to internal authentication.
package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"

	"platform/backend/internal/auth"
)

type OIDCVerifier struct {
	verifier *oidc.IDTokenVerifier
}

// NewOIDCVerifier performs provider discovery and pins the expected audience and signing algorithm.
func NewOIDCVerifier(ctx context.Context, issuerURL, audience string) (*OIDCVerifier, error) {
	provider, err := oidc.NewProvider(ctx, issuerURL)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC provider: %w", err)
	}
	return &OIDCVerifier{verifier: provider.Verifier(&oidc.Config{
		ClientID:             audience,
		SupportedSigningAlgs: []string{oidc.RS256},
	})}, nil
}

func (verifier *OIDCVerifier) Verify(ctx context.Context, rawToken string) (auth.Identity, error) {
	token, err := verifier.verifier.Verify(ctx, rawToken)
	if err != nil {
		return auth.Identity{}, fmt.Errorf("verify access token: %w", err)
	}

	var claims struct {
		Subject           string `json:"sub"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
		Email             string `json:"email"`
		RealmAccess       struct {
			Roles []string `json:"roles"`
		} `json:"realm_access"`
	}
	if err := token.Claims(&claims); err != nil {
		return auth.Identity{}, fmt.Errorf("decode access token claims: %w", err)
	}
	if strings.TrimSpace(claims.Subject) == "" {
		return auth.Identity{}, errors.New("access token has no subject")
	}

	return auth.Identity{
		Subject:           claims.Subject,
		DisplayName:       claims.Name,
		PreferredUsername: claims.PreferredUsername,
		Email:             claims.Email,
		Roles:             append([]string(nil), claims.RealmAccess.Roles...),
	}, nil
}
