// Package migrations embeds the goose SQL migrations into the binary,
// so the API can run them at startup without the .sql files on disk.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
