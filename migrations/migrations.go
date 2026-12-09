// Package migrations holds the PostgreSQL schema migrations of Plate Watch as
// goose SQL files, embedded in the binary so the service can apply them at
// startup without files on disk.
package migrations

import (
	"embed"
	"io/fs"
)

//go:embed *.sql
var files embed.FS

// FS returns the migration files, named <version>_<description>.sql, at the
// root of the returned file system. It is read-only and safe for concurrent use.
func FS() fs.FS {
	return files
}
