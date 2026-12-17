// Package fetch downloads pinned artifacts into private local storage.
package fetch

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type File struct {
	URL, SHA string
	Size     int64
}

func check(ctx context.Context, path string, want string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	hash := sha256.New()
	buf := make([]byte, 2<<20)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, e := f.Read(buf)
		hash.Write(buf[:n])
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != want {
		return fmt.Errorf("SHA-256 mismatch for %s", filepath.Base(path))
	}
	return nil
}

// Get verifies completed files on every install. Only our .part file may be
// discarded on corruption. Never replace an unrecognized existing file.
func (a File) Get(ctx context.Context, path string, progress func(int64)) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	if _, e := os.Stat(path); e == nil {
		return check(ctx, path, a.SHA)
	} else if !os.IsNotExist(e) {
		return e
	}
	part := path + ".part"
	for attempt := 0; attempt < 4; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var start int64
		if info, err := os.Stat(part); err == nil {
			start = info.Size()
		}
		if a.Size > 0 && start > a.Size {
			start = 0
		}
		if start != a.Size || start == 0 {
			err := a.resume(ctx, part, start, progress)
			if err != nil {
				if attempt == 3 {
					return fmt.Errorf("download %s: %w", filepath.Base(path), err)
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(1<<attempt) * time.Second):
				}
				continue
			}
		}
		if err := check(ctx, part, a.SHA); err != nil {
			if ctx.Err() == nil {
				os.Remove(part)
			}
			return err
		}
		return os.Rename(part, path)
	}
	return fmt.Errorf("download incomplete")
}

var client = &http.Client{Timeout: 4 * time.Hour}

func (a File) resume(ctx context.Context, path string, start int64, progress func(int64)) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if e != nil {
		return e
	}
	if start > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
	}
	r, e := client.Do(req)
	if e != nil {
		return fmt.Errorf("could not reach download host %s", req.URL.Host)
	}
	defer r.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY
	switch r.StatusCode {
	case http.StatusPartialContent:
		if !strings.HasPrefix(r.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", start)) {
			return fmt.Errorf("incorrect download range")
		}
		flags |= os.O_APPEND
	case http.StatusOK:
		flags |= os.O_TRUNC
		start = 0
	default:
		return fmt.Errorf("%s (%s)", r.Status, req.URL.Host)
	}
	f, e := os.OpenFile(path, flags, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	var last time.Time
	buf := make([]byte, 1<<20)
	for {
		n, err := r.Body.Read(buf)
		if n > 0 {
			if _, e = f.Write(buf[:n]); e != nil {
				return e
			}
			start += int64(n)
			if progress != nil && time.Since(last) > time.Second {
				progress(start)
				last = time.Now()
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("transfer interrupted")
		}
	}
	if a.Size > 0 && start != a.Size {
		return fmt.Errorf("incomplete download (%d of %d)", start, a.Size)
	}
	return f.Close()
}
