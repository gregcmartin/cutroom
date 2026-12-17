package main

import (
	"context"
	"fmt"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type frame struct {
	path             string
	t, diff, quality float64
	grid             [144]float64
}

func distance(a, b frame) float64 {
	var d float64
	for i, v := range a.grid {
		d += math.Abs(v - b.grid[i])
	}
	return d / float64(len(a.grid))
}
func sample(path string, t float64) (frame, error) {
	f := frame{path: path, t: t}
	fd, e := os.Open(path)
	if e != nil {
		return f, e
	}
	defer fd.Close()
	im, e := jpeg.Decode(fd)
	if e != nil {
		return f, e
	}
	var sum, sq float64
	for i := range f.grid {
		for dy := 0; dy < 3; dy++ {
			for dx := 0; dx < 3; dx++ {
				r, g, b, _ := im.At((i%16*6+2*dx+1)*im.Bounds().Dx()/96, (i/16*6+2*dy+1)*im.Bounds().Dy()/54).RGBA()
				f.grid[i] += (float64(r)*.299 + float64(g)*.587 + float64(b)*.114) / (65535 * 9)
			}
		}
		sum += f.grid[i]
		sq += f.grid[i] * f.grid[i]
	}
	mean := sum / 144
	f.quality = math.Sqrt(max(0, sq/144-mean*mean)) + .1*min(mean, 1-mean)
	return f, nil
}
func samples(ctx context.Context, m Media, dir string) ([]frame, error) {
	e := ff(ctx, "-protocol_whitelist", "file", "-i", m.Path, "-map", "0:V:0", "-vf", "fps=3:start_time=0:round=up,scale=384:216:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=384:216:(ow-iw)/2:(oh-ih)/2", "-q:v", "4", "-threads", "3", filepath.Join(dir, "%08d.jpg"))
	if e != nil {
		return nil, e
	}
	var frames []frame
	for i := 0; ; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		f, err := sample(filepath.Join(dir, fmt.Sprintf("%08d.jpg", i+1)), float64(i)/3)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return nil, err
		}
		if i > 0 {
			f.diff = distance(f, frames[i-1])
		}
		frames = append(frames, f)
	}
	if len(frames) == 0 {
		return nil, fmt.Errorf("no decodable frames")
	}
	return frames, nil
}

func speech(ctx context.Context, dir string, m Media, model string) ([]Cue, []float64, error) {
	if !m.Audio {
		return nil, nil, nil
	}
	wav := filepath.Join(dir, "voice.wav")
	if err := ff(ctx, "-protocol_whitelist", "file", "-i", m.Path, "-map", "0:a:0", "-vn", "-ac", "1", "-ar", "16000", "-af", "aresample=async=1:first_pts=0", "-c:a", "pcm_s16le", "-bitexact", wav); err != nil {
		return nil, nil, err
	}
	env, err := envelope(wav)
	if err != nil || model == "off" {
		return nil, env, err
	}
	loud := false
	for _, v := range env {
		if v > .003 {
			loud = true
			break
		}
	}
	if !loud {
		return nil, env, nil
	}
	base := filepath.Join(dir, "words")
	if _, err = cmd(ctx, "whisper-cli", "-m", model, "-f", wav, "-l", "auto", "-ml", "1", "-sow", "-oj", "-of", base, "-np"); err != nil {
		return nil, nil, fmt.Errorf("speech analysis failed (use -whisper off for a visual cut): %w", err)
	}
	var raw struct {
		Transcription []struct {
			Offsets struct{ From, To int }
			Text    string
		}
	}
	if err = read(base+".json", &raw); err != nil {
		return nil, nil, err
	}
	var words []Cue
	pending := ""
	for _, w := range raw.Transcription {
		s := strings.TrimSpace(w.Text)
		if s == "" || strings.HasPrefix(s, "[") || strings.HasPrefix(s, "(") || s == "♪" {
			continue
		}
		a, b := float64(w.Offsets.From)/1000, min(m.Seconds, float64(w.Offsets.To)/1000)
		if b == a && a >= 0 {
			pending += w.Text
			continue
		}
		if b > a && a >= 0 {
			words = append(words, Cue{a, b, pending + w.Text})
			pending = ""
		}
	}
	if len(words) > 0 {
		words[len(words)-1].Text += pending
	}
	return words, env, nil
}
func ends(s string, punctuation string) bool {
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(s, "\"'” "))
	return strings.ContainsRune(punctuation, r)
}

// Prefer a local valley in the audio envelope around a sentence boundary.
// Word timestamps are estimates. Move both neighboring ranges together.
func valley(t float64, env []float64) float64 {
	center := int(math.Round(t * 50))
	best, cost := t, math.Inf(1)
	for i := max(2, center-17); i <= min(len(env)-3, center+17); i++ {
		c := (env[i-2]+env[i-1]+2*env[i]+env[i+1]+env[i+2])/6 + .012*math.Abs(float64(i-center)/17)
		if c < cost {
			cost = c
			best = float64(i) / 50
		}
	}
	return best
}
func phrases(words []Cue, env []float64, dur float64) []Shot {
	var out []Shot
	for i := 0; i < len(words); {
		a := max(0, words[i].In-.16)
		if len(out) > 0 {
			a = max(a, out[len(out)-1].Out)
		}
		var speech strings.Builder
		start := i
		for i < len(words) {
			w := words[i]
			speech.WriteString(w.Text)
			i++
			length := w.Out - a
			if i == len(words) || words[i].In-w.Out > 1.1 || length >= 18 ||
				(length > 2 && ends(w.Text, ".!?。！？")) || (length > 9 && (ends(w.Text, ",;，、") || words[i].In-w.Out > .4)) {
				break
			}
		}
		b := min(dur, words[i-1].Out+.22)
		if i < len(words) && words[i].In-words[i-1].Out <= 1.1 {
			b = valley((words[i].In+words[i-1].Out)/2, env)
			b = clamp(b, words[i-1].In+.01, words[i].Out-.01)
			b = clamp(b, a+.1, dur)
			words[i-1].Out = b
			words[i].In = b
		}
		if b-a < .25 {
			if n := len(out); n > 0 {
				out[n-1].Out = max(out[n-1].Out, b)
				out[n-1].Speech += speech.String()
			}
			continue
		}
		if n := len(out); n > 0 && b-a < 2.1 && a-out[n-1].Out < .35 && b-out[n-1].In < 14 {
			out[n-1].Out = b
			out[n-1].Speech += speech.String()
			continue
		}
		words[start].In = max(a, words[start].In)
		out = append(out, Shot{In: a, Out: b, Speech: strings.TrimSpace(speech.String())})
	}
	return out
}

func visual(frames []frame, a, b float64) []Shot {
	var out []Shot
	for b-a >= .25 {
		end := b
		if b-a > 9 {
			end = a + 6
		}
		strongest := .14
		for i := int(math.Ceil((a + 1.5) * 3)); i < len(frames) && frames[i].t <= min(b-1.4, a+8); i++ {
			if frames[i].diff > strongest {
				end = frames[i].t
				strongest = frames[i].diff
			}
		}
		out = append(out, Shot{In: ms(a), Out: ms(end)})
		a = end
	}
	return out
}
func segments(frames []frame, words []Cue, env []float64, dur float64) []Shot {
	var out []Shot
	last := 0.0
	for _, s := range phrases(words, env, dur) {
		if s.In-last > 1.2 {
			out = append(out, visual(frames, last, s.In)...)
		}
		out = append(out, s)
		last = s.Out
	}
	if dur-last > 1.2 || len(out) == 0 {
		out = append(out, visual(frames, last, dur)...)
	}
	return out
}
func (j Job) illustrate(shots []Shot, frames []frame) error {
	if err := os.MkdirAll(j.file("stills"), 0700); err != nil {
		return err
	}
	for i := range shots {
		s := &shots[i]
		s.ID = i + 1
		a := min(int(math.Ceil(s.In*3)), len(frames)-1)
		b := min(len(frames), max(a+1, int(math.Ceil(s.Out*3))))
		mid := (s.In + s.Out) / 2
		first, score := a, -1.0
		for k := a; k < b; k++ {
			f := frames[k]
			s.Motion += f.diff
			q := f.quality - .14*math.Abs(f.t-mid)/(s.Out-s.In) - .08*f.diff
			if q > score {
				first, score = k, q
			}
		}
		s.Motion = ms(s.Motion / float64(b-a))
		selected := []int{first}
		second, change := -1, .065
		for k := a; k < b; k++ {
			if math.Abs(frames[first].t-frames[k].t) < 1 || frames[k].quality < .04 {
				continue
			}
			d := distance(frames[first], frames[k])
			if d > change {
				second, change = k, d
			}
		}
		if second >= 0 {
			selected = append(selected, second)
			sort.Ints(selected)
		}
		for _, k := range selected {
			file := fmt.Sprintf("stills/%06d-%d.jpg", s.ID, len(s.Frames))
			data, err := os.ReadFile(frames[k].path)
			if err != nil {
				return err
			}
			if err = atomicWrite(j.file(file), data); err != nil {
				return err
			}
			s.Frames = append(s.Frames, file)
		}
	}
	return nil
}

func (j Job) scan(ctx context.Context, m Media, whisper string) (Scan, error) {
	var s Scan
	key := hash([]any{"scan5", m, whisper})
	path := j.file("scan-" + key + ".json")
	if read(path, &s) == nil && s.Source == m && len(s.Shots) > 0 {
		return s, nil
	}
	tmp, e := os.MkdirTemp(j.Dir, ".scan-")
	if e != nil {
		return s, e
	}
	defer os.RemoveAll(tmp)
	s = Scan{Source: m}
	j.Log("Finding speech and pauses", .06)
	words, env, e := speech(ctx, tmp, m, whisper)
	if e != nil {
		return s, e
	}
	j.Log("Reading scene changes", .16)
	frames, e := samples(ctx, m, tmp)
	if e != nil {
		return s, e
	}
	s.Shots = segments(frames, words, env, m.Seconds)
	s.Wave = waveform(env)
	s.Cues = words
	if e = j.illustrate(s.Shots, frames); e != nil {
		return s, e
	}
	return s, write(path, s)
}
