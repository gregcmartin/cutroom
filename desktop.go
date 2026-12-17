package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed web
var assets embed.FS

type Status struct {
	Busy           bool
	Message, Error string
	Progress       float64
}
type studio struct {
	mu                  sync.Mutex
	work                sync.WaitGroup
	music               map[string]bool
	app                 *application.App
	ctx                 context.Context
	cancel              context.CancelFunc
	state               Status
	dir, source, export string
	project             Project
	qc                  QC
	recent              []string
}

func (s *studio) remember(dir string) {
	s.recent = slices.DeleteFunc(s.recent, func(p string) bool { return p == dir })
	s.recent = append([]string{dir}, s.recent...)
	s.recent = s.recent[:min(8, len(s.recent))]
	if os.MkdirAll(home(), 0700) == nil {
		_ = write(filepath.Join(home(), "recent.json"), s.recent)
	}
}

func (s *studio) open(dir string) error {
	dir, e := filepath.Abs(dir)
	if e != nil {
		return e
	}
	j := Job{Dir: dir}
	p, e := j.load()
	if e != nil {
		return e
	}
	if e = p.checkSource(s.ctx); e != nil {
		return e
	}
	s.dir = dir
	s.project = p
	if s.music == nil {
		s.music = map[string]bool{}
	}
	s.music[p.Finish.Music] = true
	s.export = ""
	s.qc = QC{}
	entries, _ := os.ReadDir(dir)
	for i := len(entries) - 1; i >= 0; i-- {
		if !strings.HasPrefix(entries[i].Name(), "Export ") {
			continue
		}
		d := j.file(entries[i].Name())
		var version Plan
		var finish Finish
		if read(filepath.Join(d, "edit.json"), &version) != nil || hash(version) != hash(p.Plan) {
			continue
		}
		if read(filepath.Join(d, "finish.json"), &finish) == nil && finish != p.Finish {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "cut.mp4")); err != nil {
			continue
		}
		if read(filepath.Join(d, "quality.json"), &s.qc) == nil {
			s.export = filepath.Join(d, "cut.mp4")
			break
		}
	}
	s.remember(dir)
	return nil
}

func (s *studio) launch(action func(context.Context, Report) error) error {
	if s.state.Busy {
		return fmt.Errorf("another task is running")
	}
	s.state = Status{Busy: true, Message: "Starting"}
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancel = cancel
	s.work.Add(1)
	go func() {
		defer s.work.Done()
		defer cancel()
		e := action(ctx, func(message string, progress float64) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.state.Message = message
			s.state.Progress = progress
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancel = nil
		s.state.Busy = false
		if e != nil {
			s.state.Error = e.Error()
			if errors.Is(e, context.Canceled) {
				s.state.Error = "Cancelled"
			}
		}
	}()
	return nil
}

type input struct {
	Brief, Format, Music string
	Seconds              float64
	VisualOnly, Captions bool
	Clips                []Clip
	Index                int
}

func (s *studio) api(action string, in input) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch action {
	case "status":
		return s.state, nil
	case "cancel":
		if s.cancel != nil {
			s.cancel()
		}
		return nil, nil
	case "state":
		var recent []string
		for _, path := range s.recent {
			recent = append(recent, filepath.Base(path))
		}
		return obj{"Project": s.project, "HasProject": s.dir != "", "Export": s.export != "", "Quality": s.qc, "Recent": recent, "Platform": runtime.GOOS, "Key": hash([]any{s.dir, s.export}), "Model": localModel().ID}, nil
	}
	if s.state.Busy {
		return nil, fmt.Errorf("wait for the current task")
	}
	switch action {
	case "pick", "music", "open":
		dialog := s.app.Dialog.OpenFile()
		switch action {
		case "pick":
			dialog.SetTitle("Choose a source movie").AddFilter("Movies", "*.mp4;*.mov;*.m4v;*.mkv;*.webm;*.avi;*.mts;*.mxf")
		case "music":
			dialog.SetTitle("Choose a soundtrack").AddFilter("Music", "*.mp3;*.flac;*.wav;*.m4a;*.aac;*.ogg")
		case "open":
			dialog.SetTitle("Open project.json").AddFilter("Cutroom project", "*.json")
		}
		file, e := dialog.PromptForSingleSelection()
		if e != nil || file == "" {
			return nil, e
		}
		switch action {
		case "open":
			return true, s.open(filepath.Dir(file))
		case "music":
			s.music[file] = true
			return file, nil
		default:
			m, e := probe(s.ctx, file)
			if e != nil {
				return nil, e
			}
			s.source = m.Path
			return m, nil
		}
	case "recent":
		if in.Index < 0 || in.Index >= len(s.recent) {
			return nil, fmt.Errorf("invalid project")
		}
		return true, s.open(s.recent[in.Index])
	case "install":
		return nil, s.launch(setup)
	case "create":
		path := s.source
		if path == "" {
			return nil, fmt.Errorf("choose a movie first")
		}
		opts := Options{Brief: in.Brief, Target: in.Seconds}
		if in.VisualOnly {
			opts.Whisper = "off"
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		root := filepath.Join(filepath.Dir(path), "Cutroom")
		dir := filepath.Join(root, name+" "+hash(opts)[:6])
		if _, e := os.Stat(filepath.Join(dir, "project.json")); e == nil {
			dir += " " + time.Now().Format("150405.000")
		}
		return nil, s.launch(func(ctx context.Context, log Report) error {
			j := Job{dir, log}
			if _, e := j.plan(ctx, path, opts, localModel()); e != nil {
				return e
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.open(dir)
		})
	}
	if s.dir == "" {
		return nil, fmt.Errorf("open a project first")
	}
	j := Job{Dir: s.dir}
	p := s.project
	switch action {
	case "save":
		if in.Music != "" && !s.music[in.Music] && in.Music != p.Finish.Music {
			return nil, fmt.Errorf("choose the soundtrack again")
		}
		p.Plan.Clips = in.Clips
		p.Finish = Finish{in.Format, in.Music, in.Captions}
		if err := p.validate(); err != nil {
			return nil, err
		}
		unlock, e := j.lock()
		if e != nil {
			return nil, e
		}
		defer unlock()
		if e = write(j.file("project.json"), p); e != nil {
			return nil, e
		}
		s.project = p
		s.export = ""
		s.qc = QC{}
		return true, nil
	case "export":
		return nil, s.launch(func(ctx context.Context, log Report) error {
			j.Log = log
			path, q, e := j.render(ctx, p)
			if e == nil {
				s.mu.Lock()
				s.export = path
				s.qc = q
				s.mu.Unlock()
			}
			return e
		})
	case "proxy":
		return nil, s.launch(func(ctx context.Context, log Report) error {
			log("Making a compatible playback copy", .15)
			tmp := j.file(".preview.mp4")
			defer os.Remove(tmp)
			if e := ff(ctx, "-protocol_whitelist", "file", "-i", p.Scan.Source.Path, "-map", "0:V:0", "-map", "0:a:0?", "-vf", "scale=1280:720:force_original_aspect_ratio=decrease:force_divisible_by=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "veryfast", "-crf", "22", "-c:a", "aac", "-movflags", "+faststart", tmp); e != nil {
				return e
			}
			return os.Rename(tmp, j.file("preview.mp4"))
		})
	case "reveal":
		path := s.export
		if path == "" {
			path = j.file("project.json")
		}
		return true, s.app.Env.OpenFileManager(path, true)
	}
	return nil, fmt.Errorf("unknown action")
}
func (s *studio) media(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == "" {
		return ""
	}
	switch path {
	case "/cut":
		return s.export
	case "/original":
		proxy := filepath.Join(s.dir, "preview.mp4")
		if _, e := os.Stat(proxy); e == nil {
			return proxy
		}
		return s.project.Scan.Source.Path
	}
	idx := 0
	if strings.HasSuffix(path, "/end") {
		idx = 1
		path = strings.TrimSuffix(path, "/end")
	}
	if id, e := strconv.Atoi(strings.TrimPrefix(path, "/frame/")); e == nil && id > 0 && id <= len(s.project.Scan.Shots) {
		return filepath.Join(s.dir, "stills", fmt.Sprintf("%06d-%d.jpg", id, idx))
	}
	return ""
}

func (s *studio) handler() http.Handler {
	ui, _ := fs.Sub(assets, "web")
	files := http.FileServer(http.FS(ui))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/{action}", func(w http.ResponseWriter, r *http.Request) {
		var in input
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in); err != nil {
			http.Error(w, "invalid input", 400)
			return
		}
		v, e := s.api(r.PathValue("action"), in)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if file := s.media(r.URL.Path); file != "" {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if strings.HasPrefix(r.URL.Path, "/frame/") {
				w.Header().Set("Cache-Control", "private,max-age=3600")
			}
			http.ServeFile(w, r, file)
			return
		}
		files.ServeHTTP(w, r)
	})
	return mux
}

func desktop(parent context.Context, dir string) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s := &studio{ctx: ctx, music: map[string]bool{}}
	_ = read(filepath.Join(home(), "recent.json"), &s.recent)
	if dir != "" {
		if err := s.open(dir); err != nil {
			return err
		}
	} else if len(s.recent) > 0 {
		_ = s.open(s.recent[0])
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host := listener.Addr().String()
	prefix := "/" + rand.Text()
	ui := http.StripPrefix(prefix, s.handler())
	server := http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix+"/") || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+host) {
			http.NotFound(w, r)
			return
		}
		ui.ServeHTTP(w, r)
	})}
	defer server.Close()
	go server.Serve(listener)
	app := application.New(application.Options{Name: "Cutroom", OnShutdown: func() { cancel(); s.work.Wait() }, Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true}})
	s.app = app
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Cutroom", Width: 1440, Height: 920, MinWidth: 1024, MinHeight: 700,
		BackgroundColour: application.NewRGB(18, 19, 22), URL: "http://" + host + prefix + "/",
		DefaultContextMenuDisabled: true,
	})
	go func() {
		<-ctx.Done()
		if parent.Err() != nil {
			app.Quit()
		}
	}()
	return app.Run()
}
