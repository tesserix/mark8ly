package aisetup

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
)

// photoFS presents matched photos in the layout onboard.Apply reads
// (products/<code>/<n>.<ext>), fetching each from the private bucket only when opened.
type photoFS struct {
	ctx  context.Context
	r    *Runner
	keys map[string]string // fs name → storage key
	dirs map[string][]fs.DirEntry
}

func newPhotoFS(ctx context.Context, r *Runner, photos map[string][]string, storage map[string]string) fs.FS {
	p := &photoFS{ctx: ctx, r: r, keys: map[string]string{}, dirs: map[string][]fs.DirEntry{}}
	for code, paths := range photos {
		dir := path.Join("products", code)
		for i, rel := range paths {
			key, ok := storage[rel]
			if !ok {
				continue
			}
			name := strconv.Itoa(i+1) + strings.ToLower(path.Ext(rel))
			p.keys[path.Join(dir, name)] = key
			p.dirs[dir] = append(p.dirs[dir], fs.FileInfoToDirEntry(info{name: name}))
		}
	}
	return p
}

func (p *photoFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if d, ok := p.dirs[name]; ok {
		return d, nil
	}
	return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
}

func (p *photoFS) Open(name string) (fs.File, error) {
	key, ok := p.keys[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	data, err := p.r.fetch(p.ctx, key, assistedonboarding.MaxImageBytes)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &memFile{Reader: bytes.NewReader(data), info: info{name: path.Base(name), size: int64(len(data))}}, nil
}

type info struct {
	name string
	size int64
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) Mode() fs.FileMode  { return 0o444 }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return false }
func (i info) Sys() any           { return nil }

type memFile struct {
	*bytes.Reader
	info info
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *memFile) Close() error               { return nil }
