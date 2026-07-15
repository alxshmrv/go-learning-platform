// Package migrations exposes the immutable SQL migration set to the migration command.
package migrations

import "embed"

// Files contains every goose migration shipped with the API image.
//
//go:embed *.sql
var Files embed.FS
