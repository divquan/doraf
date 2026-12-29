// Package migrations embeds the SQL that creates and changes the schema.
package migrations

import "embed"

// Files are named NNNN_description.sql and applied in that order. Never edit
// one that has been applied to a database you care about; add another.
//
//go:embed *.sql
var Files embed.FS
