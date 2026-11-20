// Package migrations embeds the versioned SQL migrations so the service
// binary and the tests apply exactly the files under version control.
package migrations

import "embed"

// FS holds every NNNN_<name>.up.sql and .down.sql file in this directory.
//
//go:embed *.sql
var FS embed.FS
