// Package migrations embeds the SQL migrations so the binary can apply them on
// startup without shipping loose files.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
