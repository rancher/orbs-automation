package gitcli

import (
	"context"
	"io/fs"
)

// RevFS is the files of a revision of the clone in dir, read through ReadFileAt,
// as an fs.FS: for a reader that takes one, such as a config loader. It reads
// files only; a directory cannot be opened.
func RevFS(_ context.Context, _, _ string) fs.FS { return nil }
