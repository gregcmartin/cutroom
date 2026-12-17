//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func quiet(c *exec.Cmd) *exec.Cmd {
	// The two upstream Linux archives each ship their own version of ggml.
	if runtime.GOOS == "linux" && strings.HasPrefix(c.Path, filepath.Join(home(), "tools")+"/") {
		c.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Dir(c.Path))
	}
	return c
}
