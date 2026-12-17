package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type QC struct {
	Duration, Expected   float64
	Width, Height, Clips int
	LUFS, TruePeak       string
	Warnings             []string
}

func shape(m Media, format string) (int, int) {
	w, h := m.Width/2*2, m.Height/2*2
	switch format {
	case "portrait":
		k := min(60, w/18, h/32)
		return 18 * k, 32 * k
	case "square":
		k := min(w, h, 1080)
		return k, k
	}
	return w, h
}

// Round cumulative positions, not individual lengths. This bounds total drift
// from fractional frame rates to half a frame, even for long sequences.
func boundaries(p Plan) []int {
	b := make([]int, len(p.Clips)+1)
	var t float64
	for i, c := range p.Clips {
		t += c.Out - c.In
		b[i+1] = max(b[i]+1, int(math.Round(t*p.Source.FPS)))
	}
	return b
}
func stamp(t float64) string {
	n := int(math.Round(max(0, t) * 1000))
	return fmt.Sprintf("%02d:%02d:%02d,%03d", n/3600000, n/60000%60, n/1000%60, n%1000)
}
func subtitles(p Project, b []int) string {
	var out strings.Builder
	count := 0
	for i, c := range p.Plan.Clips {
		at := float64(b[i]) / p.Plan.Source.FPS
		end := float64(b[i+1]) / p.Plan.Source.FPS
		var line Cue
		flush := func() {
			if line.Text != "" && line.Out > line.In {
				count++
				fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", count, stamp(line.In), stamp(line.Out), strings.TrimSpace(line.Text))
			}
			line = Cue{}
		}
		for _, w := range p.Scan.Cues {
			center := (w.In + w.Out) / 2
			if center < c.In || center >= c.Out {
				continue
			}
			start := max(at, at+w.In-c.In)
			if line.Text != "" && (start-line.Out > .6 || len([]rune(line.Text+w.Text)) > 48 || start-line.In > 3.7) {
				flush()
			}
			if line.Text == "" {
				line.In = start
			}
			line.Text += w.Text
			line.Out = min(end, at+w.Out-c.In)
			if ends(line.Text, ".!?。！？") {
				flush()
			}
		}
		flush()
	}
	return out.String()
}

func encode(ctx context.Context, m Media, c Clip, n, w, h int, path string) error {
	d := float64(n) / m.FPS
	args := []string{"-protocol_whitelist", "file", "-ss", sec(c.In), "-t", sec(d + 1/m.FPS), "-i", m.Path}
	audio := "0:a:0"
	if !m.Audio {
		args = append(args, "-f", "lavfi", "-t", sec(d), "-i", "anullsrc=r=48000:cl=stereo")
		audio = "1:a:0"
	}
	vf := fmt.Sprintf("fps=%s:start_time=0,scale=%d:%d:force_original_aspect_ratio=increase:force_divisible_by=2,crop=%d:%d:x='clip(iw*%s-ow/2,0,iw-ow)':y=(ih-oh)/2,setsar=1,tpad=stop_mode=clone:stop_duration=1,trim=end_frame=%d,setpts=PTS-STARTPTS", m.Rate, w, h, w, h, sec(c.Focus), n)
	fade := min(.012, d/4)
	af := fmt.Sprintf("aresample=48000:async=1:first_pts=0,apad,atrim=duration=%s,asetpts=PTS-STARTPTS,afade=t=in:d=%s,afade=t=out:st=%s:d=%s", sec(d), sec(fade), sec(d-fade), sec(fade))
	args = append(args, "-map", "0:V:0", "-map", audio, "-vf", vf, "-af", af, "-map_metadata", "-1", "-map_chapters", "-1", "-c:v", "libx264", "-crf", "17", "-preset", "fast", "-pix_fmt", "yuv420p", "-c:a", "pcm_s16le", "-ar", "48000", "-ac", "2", path)
	return ff(ctx, args...)
}

const loud = "loudnorm=I=-16:TP=-1.5:LRA=11"

func measurements(ctx context.Context, args []string, filter string) (map[string]string, string, error) {
	c := quiet(exec.CommandContext(ctx, "ffmpeg", append(append([]string{"-nostdin", "-hide_banner", "-nostats", "-xerror"}, args...), "-filter_complex", filter+loud+":print_format=json[a]", "-map", "[a]", "-f", "null", "-")...))
	raw, e := c.CombinedOutput()
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	s := string(raw)
	if e != nil {
		return nil, "", fmt.Errorf("sound check: %w %s", e, s[max(0, len(s)-700):])
	}
	a, z := strings.LastIndex(s, "{"), strings.LastIndex(s, "}")
	var result map[string]string
	if a < 0 || z <= a || json.Unmarshal(raw[a:z+1], &result) != nil || result["input_i"] == "" {
		return nil, "", fmt.Errorf("missing loudness measurements")
	}
	return result, s, nil
}
func normalize(info map[string]string) string {
	params := loud
	for _, v := range []struct{ from, to string }{{"input_i", "measured_I"}, {"input_tp", "measured_TP"}, {"input_lra", "measured_LRA"}, {"input_thresh", "measured_thresh"}, {"target_offset", "offset"}} {
		n, e := strconv.ParseFloat(info[v.from], 64)
		if e != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return "anull"
		}
		params += ":" + v.to + "=" + sec(n)
	}
	return params + ":linear=true"
}

func mix(ctx context.Context, p Project, list, captions, output string, d float64) error {
	args := []string{"-f", "concat", "-safe", "1", "-i", list}
	graph := "[0:a]"
	next := 1
	if track := p.Finish.Music; track != "" {
		if _, _, e := localFile(track); e != nil {
			return e
		}
		args = append(args, "-stream_loop", "-1", "-protocol_whitelist", "file", "-i", track)
		next++
		gain := "-16dB"
		if !p.Scan.Source.Audio {
			gain = "-3dB"
		}
		graph = fmt.Sprintf("[1:a]aresample=48000,aformat=channel_layouts=stereo,atrim=duration=%s,asetpts=PTS-STARTPTS,volume=%s,afade=t=in:d=%s,afade=t=out:st=%s:d=%s[bed];[0:a]asplit[program][control];[bed][control]sidechaincompress=threshold=0.025:ratio=6:attack=20:release=350[duck];[program][duck]amix=inputs=2:duration=first:normalize=0,", sec(d), gain, sec(min(.65, d/4)), sec(max(0, d-1.5)), sec(min(1.5, d)))
	}
	info, _, e := measurements(ctx, args, graph)
	if e != nil {
		return e
	}
	if captions != "" {
		args = append(args, "-i", captions)
	}
	args = append(args, "-filter_complex", graph+normalize(info)+"[a]", "-map", "0:v:0", "-map", "[a]")
	if captions != "" {
		args = append(args, "-map", fmt.Sprintf("%d:s:0", next), "-c:s", "mov_text", "-disposition:s:0", "default")
	}
	args = append(args, "-c:v", "copy", "-c:a", "aac", "-ar", "48000", "-ac", "2", "-b:a", "192k", "-t", sec(d), "-movflags", "+faststart", "-metadata", "title="+p.Plan.Title, output)
	return ff(ctx, args...)
}
func verify(ctx context.Context, p Project, file string, w, h int, expected float64) (QC, error) {
	q := QC{Clips: len(p.Plan.Clips), Expected: expected}
	m, e := probe(ctx, file)
	if e != nil {
		return q, e
	}
	if !m.Audio || m.Width != w || m.Height != h || math.Abs(expected-m.Seconds) > max(.1, 2/m.FPS) {
		return q, fmt.Errorf("invalid export streams or duration (%.3fs, expected %.3fs)", m.Seconds, expected)
	}
	q.Duration = m.Seconds
	q.Width = w
	q.Height = h
	info, log, e := measurements(ctx, []string{"-i", file, "-map", "0:v:0", "-vf", "scale=320:-2,blackdetect=d=1,freezedetect=d=3"}, "[0:a]")
	if e != nil {
		return q, e
	}
	q.LUFS = info["input_i"]
	q.TruePeak = info["input_tp"]
	if strings.Contains(log, "black_start:") {
		q.Warnings = append(q.Warnings, "Black frames for at least one second")
	}
	if strings.Contains(log, "freeze_start:") {
		q.Warnings = append(q.Warnings, "Static picture for at least three seconds")
	}
	if num(q.TruePeak) > -.5 {
		q.Warnings = append(q.Warnings, "Check peaks near full scale")
	}
	if math.Abs(m.Seconds-p.Plan.Target) > max(1, p.Plan.Target*.12) {
		q.Warnings = append(q.Warnings, "Runtime differs from the brief")
	}
	if q.LUFS == "-inf" {
		q.Warnings = append(q.Warnings, "No measurable sound")
	}
	return q, nil
}
func (j Job) render(ctx context.Context, p Project) (string, QC, error) {
	var q QC
	unlock, e := j.lock()
	if e != nil {
		return "", q, e
	}
	defer unlock()
	if e = p.validate(); e != nil {
		return "", q, e
	}
	if e = p.checkSource(ctx); e != nil {
		return "", q, e
	}
	w, h := shape(p.Scan.Source, p.Finish.Format)
	if w < 2 || h < 2 {
		return "", q, fmt.Errorf("frame too small")
	}
	temp, e := os.MkdirTemp(j.Dir, ".render-")
	if e != nil {
		return "", q, e
	}
	defer os.RemoveAll(temp)
	deliver := filepath.Join(temp, "edition")
	if e = os.Mkdir(deliver, 0700); e != nil {
		return "", q, e
	}
	b := boundaries(p.Plan)
	d := float64(b[len(b)-1]) / p.Scan.Source.FPS
	var list strings.Builder
	for i, c := range p.Plan.Clips {
		j.Log(fmt.Sprintf("Encoding clip %d of %d", i+1, len(p.Plan.Clips)), .72*float64(b[i])/float64(b[len(b)-1]))
		name := fmt.Sprintf("part%05d.mov", i)
		if e = encode(ctx, p.Scan.Source, c, b[i+1]-b[i], w, h, filepath.Join(temp, name)); e != nil {
			return "", q, e
		}
		fmt.Fprintf(&list, "file '%s'\nduration %s\n", name, sec(float64(b[i+1]-b[i])/p.Scan.Source.FPS))
	}
	manifest := filepath.Join(temp, "clips.txt")
	if e = atomicWrite(manifest, []byte(list.String())); e != nil {
		return "", q, e
	}
	caps := ""
	if p.Finish.Captions {
		if s := subtitles(p, b); s != "" {
			caps = filepath.Join(deliver, "captions.srt")
			if e = atomicWrite(caps, []byte(s)); e != nil {
				return "", q, e
			}
		}
	}
	file := filepath.Join(deliver, "cut.mp4")
	j.Log("Mixing and normalizing sound", .76)
	if e = mix(ctx, p, manifest, caps, file, d); e != nil {
		return "", q, e
	}
	j.Log("Verifying picture and audio", .91)
	q, e = verify(ctx, p, file, w, h, d)
	if e != nil {
		return "", q, e
	}
	if e = write(filepath.Join(deliver, "quality.json"), q); e != nil {
		return "", q, e
	}
	if e = write(filepath.Join(deliver, "edit.json"), p.Plan); e != nil {
		return "", q, e
	}
	if e = write(filepath.Join(deliver, "finish.json"), p.Finish); e != nil {
		return "", q, e
	}
	export := j.file("Export " + time.Now().Format("2006-01-02 150405.000"))
	if e = os.Rename(deliver, export); e != nil {
		return "", q, e
	}
	j.Log("Export ready", 1)
	return filepath.Join(export, "cut.mp4"), q, nil
}
