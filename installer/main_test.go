package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
)

// Run the production installer on disposable hosts. The loopback fixture
// exercises the vision request and rollback without downloading the 35 GB model.
func TestBundle(t *testing.T) {
	if os.Getenv("CUTROOM_BUNDLE_TEST") != "1" || os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("installer smoke test runs on hosted CI machines only")
	}
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"Qwen4-35B-fixture"}]}`)
		case "/v1/chat/completions":
			if fail.Load() {
				http.Error(w, "simulated failure", 503)
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"left\":\"red\",\"right\":\"blue\"}"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	home := filepath.Join(t.TempDir(), "Test User")
	root := filepath.Join(home, ".cache", "cutroom")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	installer := "../bin/release/Cutroom-Setup-Linux-x64.run"
	app := filepath.Join(home, ".local", "share", "cutroom", "cutroom")
	switch runtime.GOOS {
	case "windows":
		installer = "../bin/release/Cutroom-Setup-Windows-x64.exe"
		app = filepath.Join(home, "Cutroom", "Cutroom.exe")
	case "darwin":
		installer = "../bin/Install Cutroom"
		app = filepath.Join(home, "Applications", "Cutroom.app", "Contents", "MacOS", "Cutroom")
	}
	launch := func() ([]byte, error) {
		c := exec.Command(installer, "-yes", "-no-launch")
		c.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "LOCALAPPDATA="+home, "CUTROOM_HOME="+root, "CUTROOM_URL="+server.URL+"/v1", "CUTROOM_MODEL=Qwen4-35B-fixture", "CUTROOM_WHISPER=off")
		return c.CombinedOutput()
	}
	if out, err := launch(); err != nil || !bytes.Contains(out, []byte("vision passed")) {
		t.Fatalf("installation: %v\n%s", err, out)
	}
	info, err := os.Stat(app)
	if err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	if out, err := launch(); err == nil || !bytes.Contains(out, []byte("simulated failure")) {
		t.Fatalf("unexpected update result: %v\n%s", err, out)
	}
	if after, err := os.Stat(app); err != nil || !os.SameFile(info, after) {
		t.Fatal("failed update replaced existing application")
	}
}

// Verify upstream extraction layouts and dynamic linking on their own OS.
func TestTools(t *testing.T) {
	if os.Getenv("CUTROOM_BUNDLE_TEST") != "1" || runtime.GOOS == "darwin" {
		t.Skip("requires network and upstream x64 tools")
	}
	root := t.TempDir()
	for _, a := range archives() {
		t.Run(a.Name, func(t *testing.T) {
			if err := a.install(context.Background(), root); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, "tools", a.Name)
			arg := "--version"
			if a.Name == "ffmpeg" {
				dir = filepath.Join(dir, "bin")
				arg = "-version"
			}
			if a.Name == "whisper-cli" {
				arg = "-h"
			}
			c := exec.Command(filepath.Join(dir, a.Name), arg)
			if runtime.GOOS == "linux" {
				c.Env = append(os.Environ(), "LD_LIBRARY_PATH="+dir)
			}
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}
