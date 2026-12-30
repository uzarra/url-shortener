// Package migrations embeds the SQL migrations of the PostgreSQL storage.
package migrations

import "embed"

// FS holds the up and down SQL migration files.
//
//go:embed *.sql
var FS embed.FS
