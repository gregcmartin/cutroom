package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const story = "Make a concise, compelling story. Preserve the key ideas, strongest images and natural sound."

type Options struct {
	Brief, Whisper string
	Target         float64
}
type Finish struct {
	Format, Music string
	Captions      bool
}
type Project struct {
	Plan   Plan
	Scan   Scan
	Finish Finish
}

func (j Job) plan(ctx context.Context, path string, o Options, m Model) (Project, error) {
	var p Project
	media, e := probe(ctx, path)
	if e != nil {
		return p, e
	}
	if o.Target < 0 || math.IsInf(o.Target, 0) || math.IsNaN(o.Target) {
		return p, fmt.Errorf("invalid target duration")
	}
	if o.Target == 0 {
		o.Target = min(90, max(4, media.Seconds*.35))
	}
	o.Target = min(o.Target, media.Seconds)
	if strings.TrimSpace(o.Brief) == "" {
		o.Brief = story
	}
	if o.Whisper == "" {
		o.Whisper = defaultVoice()
	}
	if media.Audio && o.Whisper != "off" {
		if _, e := os.Stat(o.Whisper); e != nil {
			return p, fmt.Errorf("install Whisper or select visual only: %w", e)
		}
	}
	unlock, e := j.lock()
	if e != nil {
		return p, e
	}
	defer unlock()
	if _, e = os.Stat(j.file("project.json")); !os.IsNotExist(e) {
		return p, fmt.Errorf("completed project here, choose a new directory or use render")
	}
	key := hash([]any{media, o.Whisper})
	data, err := os.ReadFile(j.file(".source"))
	if err == nil && string(data) != key {
		return p, fmt.Errorf("different source or transcription settings here, choose a new project")
	}
	if e = atomicWrite(j.file(".source"), []byte(key)); e != nil {
		return p, e
	}
	j.Log("Starting local Qwen4-35B", .02)
	stop, e := m.start(ctx)
	if e != nil {
		return p, e
	}
	defer stop()
	p.Scan, e = j.scan(ctx, media, o.Whisper)
	if e != nil {
		return p, e
	}
	if e = j.watch(ctx, m, &p.Scan, o.Brief); e != nil {
		return p, e
	}
	p.Plan, e = j.direct(ctx, m, p.Scan, o.Brief, o.Target)
	if e != nil {
		return p, e
	}
	p.Finish = Finish{Format: "source", Captions: len(p.Scan.Cues) > 0}
	if e = p.validate(); e != nil {
		return p, e
	}
	if e = write(j.file("project.json"), p); e != nil {
		return p, e
	}
	j.Log("Cut ready", 1)
	return p, nil
}

func (p Project) validate() error {
	m := p.Scan.Source
	if p.Plan.Source != m || !(m.FPS >= 1 && m.FPS <= 120 && m.Seconds > 0) || m.Width < 2 || m.Height < 2 {
		return fmt.Errorf("invalid project media")
	}
	if len(p.Plan.Clips) == 0 {
		return fmt.Errorf("keep at least one clip")
	}
	var last []Clip
	for i, c := range p.Plan.Clips {
		if c.ID < 1 || c.ID > len(p.Scan.Shots) || !(c.In >= 0 && c.Out <= m.Seconds+.001 && c.Out-c.In >= .2 && c.Focus >= 0 && c.Focus <= 1) {
			return fmt.Errorf("clip %d has invalid source bounds or focus", i+1)
		}
		for _, v := range last {
			if c.In < v.Out-.001 && c.Out > v.In+.001 {
				return fmt.Errorf("clip %d overlaps another source range", i+1)
			}
		}
		last = append(last, c)
	}
	switch p.Finish.Format {
	case "source", "portrait", "square":
	default:
		return fmt.Errorf("unsupported frame shape")
	}
	return nil
}
func (j Job) load() (Project, error) {
	var p Project
	if e := read(j.file("project.json"), &p); e != nil {
		return p, e
	}
	return p, p.validate()
}
func (p Project) checkSource(ctx context.Context) error {
	m, e := probe(ctx, p.Scan.Source.Path)
	if e != nil {
		return e
	}
	if m != p.Scan.Source {
		return fmt.Errorf("original movie changed since analysis, create a new cut")
	}
	return nil
}
func projectDir(root, path string, o Options) string {
	return filepath.Join(root, "cut-"+hash([]any{path, o}))
}
