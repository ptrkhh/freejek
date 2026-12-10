// Package migrations holds the database schema as SQL files, run in name order by store.Migrate.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
