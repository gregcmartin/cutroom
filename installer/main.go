// The release builder embeds the application and notices. This executable
// needs only the host terminal, so it can bootstrap a missing Linux webview.
package main

import (
	"bufio"
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gregcmartin/cutroom/internal/fetch"
)

//go:embed all:payload
var bundle embed.FS

var input = bufio.NewReader(os.Stdin)
var yes = flag.Bool("yes", false, "install prerequisites and verify models without prompting")
var noLaunch = flag.Bool("no-launch", false, "do not open the editor after installation")

func run(ctx context.Context, program string, args ...string) error {
	c := exec.CommandContext(ctx, program, args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(program), err)
	}
	return nil
}
func exists(p string) bool       { _, e := os.Stat(p); return e == nil }
func available(name string) bool { _, e := exec.LookPath(name); return e == nil }

func confirm(question string) bool {
	if *yes {
		return true
	}
	fmt.Print(question + " [Y/n] ")
	line, e := input.ReadString('\n')
	if e != nil {
		return false
	}
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "" || line == "y" || line == "yes"
}

func prerequisites(ctx context.Context, root string) error {
	switch runtime.GOOS {
	case "darwin":
		os.Setenv("PATH", os.Getenv("PATH")+":/opt/homebrew/bin:/usr/local/bin")
		var packages []string
		if !available("ffmpeg") || !available("ffprobe") {
			packages = append(packages, "ffmpeg")
		}
		if !available("whisper-cli") && os.Getenv("CUTROOM_WHISPER") != "off" {
			packages = append(packages, "whisper.cpp")
		}
		if !available("omlx") && os.Getenv("CUTROOM_URL") == "" {
			packages = append(packages, "jundot/omlx/omlx")
		}
		if len(packages) == 0 {
			return nil
		}
		if !available("brew") {
			if !confirm("Homebrew is needed for the missing tools. Install it from the official installer?") {
				return fmt.Errorf("Homebrew setup declined")
			}
			file := fetch.File{URL: "https://raw.githubusercontent.com/Homebrew/install/d8ffea0653ca1f246393a66aeea69383e61ebdeb/install.sh", SHA: "1a3e980f037257256f665a6dd3a67091d6f760e62459ea73c1bbd2e454c6530b"}
			path := filepath.Join(root, "tools", "install-brew-d8ffea.sh")
			if err := file.Get(ctx, path, nil); err != nil {
				return err
			}
			if err := run(ctx, "/bin/bash", path); err != nil {
				return err
			}
		}
		return run(ctx, "brew", append([]string{"install"}, packages...)...)
	case "linux":
		packages := []string{"libgtk-4-1", "libwebkitgtk-6.0-4", "ffmpeg", "gstreamer1.0-libav", "gstreamer1.0-plugins-good", "gstreamer1.0-plugins-bad"}
		var missing []string
		for _, p := range packages {
			out, _ := exec.CommandContext(ctx, "dpkg-query", "-W", "-f=${Status}", p).Output()
			if !strings.Contains(string(out), "install ok installed") {
				missing = append(missing, p)
			}
		}
		if len(missing) > 0 {
			if !available("apt-get") {
				return fmt.Errorf("use the Ubuntu installer on Ubuntu 24.04 or build from source")
			}
			if err := run(ctx, "sudo", "apt-get", "update"); err != nil {
				return err
			}
			if err := run(ctx, "sudo", append([]string{"apt-get", "install", "-y"}, missing...)...); err != nil {
				return err
			}
		}
	}
	for _, a := range archives() {
		if a.Name == "whisper-cli" && os.Getenv("CUTROOM_WHISPER") == "off" {
			continue
		}
		if a.Name == "llama-server" && os.Getenv("CUTROOM_URL") != "" {
			continue
		}
		if available(a.Name) && (a.Name != "ffmpeg" || available("ffprobe")) {
			continue
		}
		if err := a.install(ctx, root); err != nil {
			return err
		}
	}
	return nil
}

type archive struct {
	Name, URL, SHA string
	Size           int64
	Strip          int
}

func archives() []archive {
	const llama = "https://github.com/ggml-org/llama.cpp/releases/download/b13408/llama-b13408-bin-"
	const whisper = "https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-"
	if runtime.GOOS == "windows" {
		return []archive{
			{"llama-server", llama + "win-cpu-x64.zip", "e5b58f6bf608aba20322489b706bd32138be3e5a5dcdc582690d4431828f1687", 27546087, 0},
			{"whisper-cli", whisper + "x64.zip", "ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b", 9168428, 1},
			{"ffmpeg", "https://github.com/GyanD/codexffmpeg/releases/download/9.1/ffmpeg-9.1-essentials_build.zip", "b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd", 119467219, 1},
		}
	}
	return []archive{
		{"llama-server", llama + "ubuntu-x64.tar.gz", "1e9215289c19bd7adf460cdf61c59a5ad33a6e549192857794711759100aa989", 24617966, 1},
		{"whisper-cli", whisper + "ubuntu-x64.tar.gz", "a6199027fe5b4239c84171d2bca4c0ff44ec86a515494d5a39b237b212d429bd", 10413708, 1},
	}
}
func (a archive) install(ctx context.Context, root string) error {
	dir := filepath.Join(root, "tools", a.Name)
	fileName := a.Name
	if a.Name == "ffmpeg" {
		fileName = filepath.Join("bin", "ffmpeg")
	}
	if runtime.GOOS == "windows" {
		fileName += ".exe"
	}
	if exists(filepath.Join(dir, fileName)) {
		return nil
	}
	fmt.Println("Installing", a.Name)
	file := fetch.File{URL: a.URL, SHA: a.SHA, Size: a.Size}
	path := filepath.Join(root, "downloads", filepath.Base(a.URL))
	if err := file.Get(ctx, path, nil); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dir), ".tool-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := run(ctx, "tar", "-xf", path, "-C", stage, fmt.Sprintf("--strip-components=%d", a.Strip)); err != nil {
		return err
	}
	if !exists(filepath.Join(stage, fileName)) {
		return fmt.Errorf("%s missing after extraction", a.Name)
	}
	return os.Rename(stage, dir)
}

func copyApp(dir string) error {
	entries, err := fs.Sub(bundle, "payload/app")
	if err != nil {
		return err
	}
	return fs.WalkDir(entries, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(path, 0755)
		}
		data, err := fs.ReadFile(entries, name)
		if err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if d.Name() == "cutroom" || d.Name() == "Cutroom" || strings.HasSuffix(name, ".exe") {
			mode = 0755
		}
		return os.WriteFile(path, data, mode)
	})
}

func install(ctx context.Context) error {
	if _, err := fs.Stat(bundle, "payload/app"); err != nil {
		return fmt.Errorf("empty installer, run scripts/bundle.sh to build it")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	root := os.Getenv("CUTROOM_HOME")
	if root == "" {
		root = filepath.Join(home, ".cache", "cutroom")
	}
	dest := filepath.Join(home, ".local", "share", "cutroom")
	cli, app := "cutroom", "cutroom"
	switch runtime.GOOS {
	case "darwin":
		dest = filepath.Join(home, "Applications", "Cutroom.app")
		app = filepath.Join("Contents", "MacOS", "Cutroom")
		cli = app
	case "windows":
		if os.Getenv("LOCALAPPDATA") == "" {
			return fmt.Errorf("missing LOCALAPPDATA")
		}
		dest = filepath.Join(os.Getenv("LOCALAPPDATA"), "Cutroom")
		app = "Cutroom.exe"
		cli = "cutroom-cli.exe"
	}
	fmt.Println("\nCutroom   /   Local video editor")
	fmt.Println("Application ", dest)
	fmt.Println("Models      ", root)
	fmt.Println("Installs missing media and inference tools, verifies Qwen4-35B and Whisper, then checks vision.")
	if os.Getenv("CUTROOM_URL") == "" {
		gb := 34
		if runtime.GOOS == "darwin" {
			gb = 36
		}
		fmt.Printf("About %d GB to download on a new install. Allow 40 GB free. Verified files are reused.\n", gb)
	} else {
		fmt.Println("Using your configured local model server.")
	}
	if runtime.GOOS == "linux" {
		fmt.Println("Missing system packages are installed with sudo apt-get.")
	}
	if runtime.GOOS == "darwin" {
		fmt.Println("Missing tools are installed with Homebrew.")
	}
	if _, err = fs.Stat(bundle, "payload/app/"+filepath.ToSlash(app)); err != nil {
		return fmt.Errorf("incorrect installer payload for %s", runtime.GOOS)
	}
	if exists(dest) && !exists(filepath.Join(dest, app)) {
		return fmt.Errorf("unexpected directory at %s, leaving it untouched", dest)
	}
	if !confirm("Install or update Cutroom?") {
		return nil
	}
	if err := prerequisites(ctx, root); err != nil {
		return err
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	temp, err := os.MkdirTemp(parent, ".cutroom-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	staged := filepath.Join(temp, filepath.Base(dest))
	if err = copyApp(staged); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		if err = run(ctx, "codesign", "--verify", "--strict", staged); err != nil {
			return err
		}
	}
	fmt.Println("Checking downloads. Run this installer again to resume after an interruption.")
	if err = run(ctx, filepath.Join(staged, cli), "setup"); err != nil {
		return err
	}
	fmt.Println("Testing local vision. Loading a large model can take several minutes.")
	if err = run(ctx, filepath.Join(staged, cli), "doctor"); err != nil {
		return err
	}
	old := ""
	if exists(dest) {
		old = dest + ".previous-" + time.Now().Format("20060102-150405.000")
		if err = os.Rename(dest, old); err != nil {
			return fmt.Errorf("close Cutroom and retry: %w", err)
		}
	}
	if err = os.Rename(staged, dest); err != nil {
		if old != "" {
			if e := os.Rename(old, dest); e != nil {
				return fmt.Errorf("install failed, previous version is at %s: %w", old, err)
			}
		}
		return err
	}
	program := filepath.Join(dest, app)
	if err = shortcut(ctx, home, program); err != nil {
		fmt.Println("Could not create launcher.", err)
	}
	if old != "" {
		fmt.Println("Previous installation saved at", old)
	}
	fmt.Println("Installed", program)
	if *noLaunch {
		return nil
	}
	if runtime.GOOS == "darwin" {
		return run(ctx, "open", dest)
	}
	return exec.Command(program).Start()
}

func shortcut(ctx context.Context, home, program string) error {
	switch runtime.GOOS {
	case "windows":
		os.Setenv("CUTROOM_SHORTCUT_TARGET", program)
		return run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `$w=New-Object -ComObject WScript.Shell; $s=$w.CreateShortcut((Join-Path ([Environment]::GetFolderPath('Programs')) 'Cutroom.lnk')); $s.TargetPath=$env:CUTROOM_SHORTCUT_TARGET; $s.Save()`)
	case "linux":
		dir := filepath.Join(home, ".local", "share", "applications")
		if e := os.MkdirAll(dir, 0755); e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(dir, "cutroom.desktop"), []byte(fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Cutroom\nExec=%q\nTerminal=false\nCategories=AudioVideo;Video;\n", program)), 0644)
	}
	return nil
}
func main() {
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := install(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "Setup stopped.", err)
		if !*yes {
			fmt.Println("Press Enter to close.")
			input.ReadString('\n')
		}
		os.Exit(1)
	}
}
