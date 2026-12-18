package gitcli

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"time"
)

// RevFS is the files of a revision of the clone in dir, read through ReadFileAt,
// as an fs.FS: for a reader that takes one, such as a config loader. It reads
// files only; a directory cannot be opened.
func RevFS(ctx context.Context, dir, rev string) fs.FS { return revFS{ctx, dir, rev} }

type revFS struct {
	ctx      context.Context
	dir, rev string
}

func (r revFS) ReadFile(name string) ([]byte, error) { return r.read("read", name) }

func (r revFS) Open(name string) (fs.File, error) {
	data, err := r.read("open", name)
	if err != nil {
		return nil, err
	}
	return &revFile{Reader: bytes.NewReader(data), info: revInfo{name: path.Base(name), size: int64(len(data))}}, nil
}

// read reads a file, with an error that names op and the file as fs.PathError does.
func (r revFS) read(op, name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	data, err := ReadFileAt(r.ctx, r.dir, r.rev, name)
	if err != nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: err}
	}
	return data, nil
}

// revFile is a file of a revision, read whole.
type revFile struct {
	*bytes.Reader
	info revInfo
}

func (f *revFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *revFile) Close() error               { return nil }

type revInfo struct {
	name string
	size int64
}

func (i revInfo) Name() string       { return i.name }
func (i revInfo) Size() int64        { return i.size }
func (i revInfo) Mode() fs.FileMode  { return 0o444 }
func (i revInfo) ModTime() time.Time { return time.Time{} }
func (i revInfo) IsDir() bool        { return false }
func (i revInfo) Sys() any           { return nil }
