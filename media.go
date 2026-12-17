package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/gofrs/flock"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type Media struct {
	Path           string
	Size, Modified int64
	Seconds, FPS   float64
	Rate           string
	Width, Height  int
	Audio          bool
}
type Cue struct {
	In, Out float64
	Text    string
}
type Shot struct {
	ID          int
	In, Out     float64
	Speech      string
	Frames      []string
	Motion      float64
	Description string
	Score       int
	Focus       *float64
}
type Scan struct {
	Source Media
	Cues   []Cue
	Wave   []float64
	Shots  []Shot
}
type Clip struct {
	ID      int
	In, Out float64
	Focus   float64
	Reason  string
}
type Plan struct {
	Title, Summary, Brief, Model string
	Source                       Media
	Target                       float64
	Clips                        []Clip
}
type Report func(string, float64)
type Job struct {
	Dir string
	Log Report
}

func (j Job) file(s string) string { return filepath.Join(j.Dir, s) }
func (j Job) lock() (func(), error) {
	if err := os.MkdirAll(j.Dir, 0700); err != nil {
		return nil, err
	}
	l := flock.New(j.file(".lock"))
	ok, err := l.TryLock()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("project already in use")
	}
	return func() { l.Unlock() }, nil
}
func hash(a any) string { b, _ := json.Marshal(a); return fmt.Sprintf("%x", sha256.Sum256(b))[:20] }
func write(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(path, append(b, '\n'))
}
func atomicWrite(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".saving-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func read(path string, v any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, v); e != nil {
		return fmt.Errorf("%s: %w", path, e)
	}
	return nil
}
func sec(f float64) string          { return strconv.FormatFloat(f, 'f', 6, 64) }
func ms(f float64) float64          { return math.Round(f*1000) / 1000 }
func clamp(x, a, b float64) float64 { return min(max(a, x), b) }
func num(s string) float64          { v, _ := strconv.ParseFloat(s, 64); return v }
func cmd(ctx context.Context, program string, args ...string) ([]byte, error) {
	c := quiet(exec.CommandContext(ctx, program, args...))
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 1500 {
			msg = msg[len(msg)-1500:]
		}
		return nil, fmt.Errorf("%s: %w %s", program, err, msg)
	}
	return stdout.Bytes(), nil
}
func ff(ctx context.Context, args ...string) error {
	_, err := cmd(ctx, "ffmpeg", append([]string{"-nostdin", "-hide_banner", "-v", "error", "-xerror", "-y"}, args...)...)
	return err
}
func localFile(path string) (string, os.FileInfo, error) {
	p, e := filepath.Abs(path)
	if e != nil {
		return "", nil, e
	}
	i, e := os.Stat(p)
	if e != nil {
		return "", nil, e
	}
	if !i.Mode().IsRegular() {
		return "", nil, fmt.Errorf("expected a local file at %s", p)
	}
	return p, i, nil
}
func probe(ctx context.Context, path string) (Media, error) {
	p, i, e := localFile(path)
	if e != nil {
		return Media{}, e
	}
	m := Media{Path: p, Size: i.Size(), Modified: i.ModTime().UnixNano()}
	raw, e := cmd(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-show_streams", "-show_format", "-of", "json", p)
	if e != nil {
		return m, e
	}
	var data struct {
		Format struct {
			Duration string
			Name     string `json:"format_name"`
		}
		Streams []struct {
			Kind          string `json:"codec_type"`
			Rate          string `json:"avg_frame_rate"`
			Width, Height int
			Duration      string
			Transfer      string `json:"color_transfer"`
			Disposition   struct {
				Pic int `json:"attached_pic"`
			}
			Rotation []struct{ Rotation int } `json:"side_data_list"`
		}
	}
	if e = json.Unmarshal(raw, &data); e != nil {
		return m, e
	}
	switch data.Format.Name {
	case "hls", "concat", "dash":
		return m, fmt.Errorf("use a self-contained movie file")
	}
	for _, s := range data.Streams {
		if s.Kind == "audio" {
			m.Audio = true
		}
		if s.Kind != "video" || s.Disposition.Pic != 0 || m.Width > 0 {
			continue
		}
		if s.Transfer == "smpte2084" || s.Transfer == "arib-std-b67" {
			return m, fmt.Errorf("HDR source detected, convert to SDR first to preserve color")
		}
		m.Width, m.Height = s.Width, s.Height
		for _, r := range s.Rotation {
			if r.Rotation%180 != 0 {
				m.Width, m.Height = m.Height, m.Width
			}
		}
		m.Seconds = num(s.Duration)
		n, d, _ := strings.Cut(s.Rate, "/")
		m.Rate = s.Rate
		m.FPS = num(n) / num(d)
		if !(m.FPS >= 1 && m.FPS <= 120) || num(d) > 1001 {
			m.FPS = 30
			m.Rate = "30"
		}
	}
	if m.Seconds == 0 {
		m.Seconds = num(data.Format.Duration)
	}
	if m.Width < 2 || m.Height < 2 || !(m.Seconds >= 0.25 && m.Seconds < 86400) {
		return m, fmt.Errorf("expected a movie between 0.25 seconds and 24 hours")
	}
	return m, nil
}

// Only keep a compact envelope of the analysis WAV. Each bin spans 20 ms.
func envelope(path string) ([]float64, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	if _, e = f.Seek(44, io.SeekStart); e != nil {
		return nil, e
	}
	var out []float64
	buf := make([]byte, 640)
	for {
		n, err := io.ReadFull(f, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, err
		}
		if n < 2 {
			break
		}
		sum := 0.0
		for k := 0; k+1 < n; k += 2 {
			a := int16(uint16(buf[k]) | uint16(buf[k+1])<<8)
			sum += float64(a) * float64(a)
		}
		out = append(out, math.Sqrt(sum/float64(n/2))/32768)
	}
	return out, nil
}
func waveform(env []float64) []float64 {
	step := max(1, (len(env)+11999)/12000)
	var w []float64
	for i := 0; i < len(env); i += step {
		peak := 0.0
		for _, v := range env[i:min(i+step, len(env))] {
			peak = max(peak, v)
		}
		w = append(w, ms(min(1, math.Sqrt(peak*2))))
	}
	return w
}
