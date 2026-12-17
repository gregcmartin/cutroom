package fetch

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeAndVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=2-" {
			t.Error("missing Range")
		}
		w.Header().Set("Content-Range", "bytes 2-4/5")
		w.WriteHeader(206)
		w.Write([]byte("llo"))
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "model")
	if e := os.WriteFile(path+".part", []byte("he"), 0600); e != nil {
		t.Fatal(e)
	}
	a := File{srv.URL, fmt.Sprintf("%x", sha256.Sum256([]byte("hello"))), 5}
	if e := a.Get(context.Background(), path, nil); e != nil {
		t.Fatal(e)
	}
	srv.Close()
	if e := a.Get(context.Background(), path, nil); e != nil {
		t.Fatal(e)
	}
	a.SHA = "invalid"
	if a.Get(context.Background(), path, nil) == nil {
		t.Fatal("accepted wrong digest")
	}
}
