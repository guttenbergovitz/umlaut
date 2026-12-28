package snapshot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// DirSink keeps the public copy in a directory, for development and for a host that serves files from disk.
type DirSink struct{ Dir string }

// checkKey refuses keys that could leave the directory.
func checkKey(key string) error {
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("snapshot: key %q is not a clean path", key)
		}
	}
	return nil
}

// Put writes an object atomically: a temporary file in the same directory, then a rename.
func (d DirSink) Put(_ context.Context, key string, body []byte) error {
	if err := checkKey(key); err != nil {
		return err
	}
	path := filepath.Join(d.Dir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

// Delete removes an object, or does nothing when it is absent.
func (d DirSink) Delete(_ context.Context, key string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(d.Dir, filepath.FromSlash(key))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// List returns the keys under the directory that start with prefix.
func (d DirSink) List(_ context.Context, prefix string) ([]string, error) {
	var keys []string
	err := filepath.WalkDir(d.Dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || strings.HasPrefix(e.Name(), ".snapshot-") {
			return nil
		}
		rel, err := filepath.Rel(d.Dir, path)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return keys, err
}

var (
	dirMu      sync.Map // absolute directory path -> *sync.Mutex
	dirObjVers sync.Map // absolute file path -> last written snapshot version (int64)
)

func (d DirSink) lockDir() *sync.Mutex {
	abs, err := filepath.Abs(d.Dir)
	if err != nil {
		abs = d.Dir
	}
	m, _ := dirMu.LoadOrStore(abs, &sync.Mutex{})
	return m.(*sync.Mutex)
}

func (d DirSink) absKey(key string) string {
	p := filepath.Join(d.Dir, filepath.FromSlash(key))
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func fileETag(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// GetVersioned reads a file and its content hash ETag (ADR 0070).
func (d DirSink) GetVersioned(_ context.Context, key string) ([]byte, string, int64, error) {
	if err := checkKey(key); err != nil {
		return nil, "", 0, err
	}
	body, err := os.ReadFile(filepath.Join(d.Dir, filepath.FromSlash(key)))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, "", 0, ErrObjectNotFound
		}
		return nil, "", 0, err
	}
	var ver int64
	if v, ok := dirObjVers.Load(d.absKey(key)); ok {
		ver, _ = v.(int64)
	}
	return body, fileETag(body), ver, nil
}

// PutVersioned atomically replaces a file only when its content hash matches etag (or the file is absent
// when etag is "").
func (d DirSink) PutVersioned(ctx context.Context, key string, body []byte, etag string, version int64) (bool, error) {
	mu := d.lockDir()
	mu.Lock()
	defer mu.Unlock()
	cur, _, _, err := d.GetVersioned(ctx, key)
	if err != nil && !errors.Is(err, ErrObjectNotFound) {
		return false, err
	}
	curETag := ""
	if err == nil {
		curETag = fileETag(cur)
	}
	if (etag == "" && curETag != "") || (etag != "" && etag != curETag) {
		return false, nil
	}
	if err := d.Put(ctx, key, body); err != nil {
		return false, err
	}
	dirObjVers.Store(d.absKey(key), version)
	return true, nil
}

// DeleteVersioned removes a file only when its content hash matches etag.
func (d DirSink) DeleteVersioned(ctx context.Context, key string, etag string) (bool, error) {
	mu := d.lockDir()
	mu.Lock()
	defer mu.Unlock()
	cur, _, _, err := d.GetVersioned(ctx, key)
	if errors.Is(err, ErrObjectNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if etag != "" && etag != fileETag(cur) {
		return false, nil
	}
	if err := d.Delete(ctx, key); err != nil {
		return false, err
	}
	dirObjVers.Delete(d.absKey(key))
	return true, nil
}
