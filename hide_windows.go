package main

import (
	"os/exec"
	"syscall"
)

// Keep console windows from flashing for every FFmpeg seek in the GUI.
func quiet(c *exec.Cmd) *exec.Cmd { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}; return c }
