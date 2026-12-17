package main

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip(e)
	}
	ctx := context.Background()
	for _, audio := range []bool{true, false} {
		dir := t.TempDir()
		j := Job{dir, func(s string, f float64) {}}
		path := j.file("original's sample.mp4")
		args := []string{"-f", "lavfi", "-i", "testsrc2=s=320x180:r=30000/1001:d=4"}
		if audio {
			args = append(args, "-f", "lavfi", "-i", "sine=f=400:d=4")
		}
		if e := ff(ctx, append(args, "-c:v", "libx264", path)...); e != nil {
			t.Fatal(e)
		}
		m, e := probe(ctx, path)
		if e != nil {
			t.Fatal(e)
		}
		scan, e := j.scan(ctx, m, "off")
		if e != nil {
			t.Fatal(e)
		}
		scan.Cues = []Cue{{.4, .9, " One"}, {2.4, 2.8, " Two"}}
		p := Project{Plan: Plan{Source: m, Clips: []Clip{{1, 2, 3.5, .4, ""}, {1, .25, 1.25, .5, ""}}, Target: 2.5}, Scan: scan, Finish: Finish{Format: "portrait", Captions: true}}
		if !audio {
			p.Finish.Music = j.file("bed.wav")
			if e = ff(ctx, "-f", "lavfi", "-i", "sine=f=250:d=1", p.Finish.Music); e != nil {
				t.Fatal(e)
			}
		}
		file, q, e := j.render(ctx, p)
		if e != nil {
			t.Fatal(e)
		}
		if q.Width*16 != q.Height*9 || math.Abs(q.Duration-2.5) > .04 || math.Abs(num(q.LUFS)+16) > 2 {
			t.Fatalf("%+v", q)
		}
		caps, err := os.ReadFile(filepath.Join(filepath.Dir(file), "captions.srt"))
		if err != nil || !strings.Contains(string(caps), "Two") || strings.Index(string(caps), "Two") > strings.Index(string(caps), "One") {
			t.Fatalf("captions %v %s", err, caps)
		}
		if _, e = os.Stat(path); e != nil {
			t.Fatal(e)
		}
	}
}
