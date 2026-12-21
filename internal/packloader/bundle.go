package packloader

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/tenant/overlay"
)

func LoadFromBundle(bundle overlay.ConfigBundle, label string) (*Runtime, error) {
	if len(bundle.PackFiles) == 0 {
		return nil, fmt.Errorf("pack bundle %s: thiếu pack_files", label)
	}
	return LoadFS(NewMemoryPackFS(bundle.PackFiles), label)
}

func NewMemoryPackFS(files map[string]string) fs.FS {
	return newMemoryPackFS(files)
}

func ReadPackFiles(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := make(map[string]string)
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".json") && !strings.HasSuffix(e.Name(), ".yaml")) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		files[e.Name()] = string(b)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("pack %s: không có tệp .json/.yaml nào", dir)
	}
	return files, nil
}

func BuildFullConfigBundle(rt *Runtime, packFiles map[string]string) overlay.ConfigBundle {
	b := BuildConfigBundle(rt)
	if len(packFiles) > 0 {
		cp := make(map[string]string, len(packFiles))
		for k, v := range packFiles {
			cp[k] = v
		}
		b.PackFiles = cp
	}
	return b
}

type memoryPackFS struct {
	files map[string]string
}

func newMemoryPackFS(files map[string]string) *memoryPackFS {
	cp := make(map[string]string, len(files))
	for k, v := range files {
		clean := strings.TrimPrefix(filepath.ToSlash(k), "./")
		if clean == "" || strings.Contains(clean, "/") || strings.Contains(clean, "..") {
			continue
		}
		cp[clean] = v
	}
	return &memoryPackFS{files: cp}
}

func (m *memoryPackFS) Open(name string) (fs.File, error) {
	if name == "." {
		return &memoryPackDir{entries: m.dirEntries()}, nil
	}
	data, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return &memoryPackFile{name: name, data: []byte(data), r: bytes.NewReader([]byte(data))}, nil
}

func (m *memoryPackFS) ReadFile(name string) ([]byte, error) {
	data, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return []byte(data), nil
}

func (m *memoryPackFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	return m.dirEntries(), nil
}

func (m *memoryPackFS) dirEntries() []fs.DirEntry {
	names := make([]string, 0, len(m.files))
	for k := range m.files {
		names = append(names, k)
	}
	slices.Sort(names)
	out := make([]fs.DirEntry, 0, len(names))
	for _, n := range names {
		out = append(out, memoryFileInfo{name: n, size: int64(len(m.files[n]))})
	}
	return out
}

type memoryPackFile struct {
	name string
	data []byte
	r    *bytes.Reader
}

func (f *memoryPackFile) Stat() (fs.FileInfo, error) {
	return memoryFileInfo{name: f.name, size: int64(len(f.data))}, nil
}
func (f *memoryPackFile) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *memoryPackFile) Close() error               { return nil }

type memoryPackDir struct {
	entries []fs.DirEntry
	offset  int
}

func (d *memoryPackDir) Stat() (fs.FileInfo, error) {
	return memoryFileInfo{name: ".", dir: true}, nil
}
func (d *memoryPackDir) Read([]byte) (int, error) { return 0, io.EOF }
func (d *memoryPackDir) Close() error             { return nil }
func (d *memoryPackDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		rem := d.entries[d.offset:]
		d.offset = len(d.entries)
		return rem, nil
	}
	if d.offset >= len(d.entries) {
		return nil, io.EOF
	}
	end := min(d.offset+n, len(d.entries))
	out := d.entries[d.offset:end]
	d.offset = end
	return out, nil
}

type memoryFileInfo struct {
	name string
	size int64
	dir  bool
}

func (i memoryFileInfo) Name() string               { return i.name }
func (i memoryFileInfo) Size() int64                { return i.size }
func (i memoryFileInfo) IsDir() bool                { return i.dir }
func (i memoryFileInfo) ModTime() time.Time         { return time.Time{} }
func (i memoryFileInfo) Sys() any                   { return nil }
func (i memoryFileInfo) Type() fs.FileMode          { return i.Mode().Type() }
func (i memoryFileInfo) Info() (fs.FileInfo, error) { return i, nil }
func (i memoryFileInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
