// Package auth validates external identity and exposes a small internal identity model.
package auth

import "context"

const (
	RoleStudent = "student"
	RoleAdmin   = "admin"
)

// Identity is the trusted request identity derived from a verified access token.
type Identity struct {
	Subject           string
	DisplayName       string
	PreferredUsername string
	Email             string
	Roles             []string
}

func (identity Identity) HasRole(want string) bool {
	for _, role := range identity.Roles {
		if role == want {
			return true
		}
	}
	return false
}

// Verifier is consumed by the HTTP authentication boundary.
type Verifier interface {
	Verify(context.Context, string) (Identity, error)
}
