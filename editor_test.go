package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBudget(t *testing.T) {
	shots := map[int]Shot{}
	plan := Plan{Target: 55}
	times := []float64{9.12, 8.12, 5.98, 5.08, 6.86, 14.16, 6, 4.92, 10.85, 8.92, 8.98}
	for i, d := range times {
		shots[i+1] = Shot{ID: i + 1, Score: 7}
		plan.Clips = append(plan.Clips, Clip{ID: i + 1, Out: d})
	}
	options := fit(plan, nil, shots)
	if len(options) == 0 {
		t.Fatal("no feasible edit")
	}
	for _, v := range options {
		if math.Abs(duration(v)-55) > 1.38 {
			t.Errorf("bad duration %f", duration(v))
		}
		last := 0
		for _, c := range v {
			if c.ID <= last {
				t.Fatal("repeated or reordered clip")
			}
			last = c.ID
		}
	}
}
func TestShortlistIncludesTail(t *testing.T) {
	s := make([]Shot, 500)
	for i := range s {
		s[i].ID = i + 1
	}
	s[499].Score = 10
	list := shortlist(s, 144)
	if len(list) != 144 || list[143].ID != 500 || list[0].ID != 1 {
		t.Fatal("lost temporal coverage")
	}
}
func TestValidationAndFrameDrift(t *testing.T) {
	m := Media{Width: 640, Height: 360, Seconds: 600, FPS: 30000.0 / 1001}
	p := Project{Scan: Scan{Source: m, Shots: []Shot{{ID: 1}}}, Plan: Plan{Source: m}, Finish: Finish{Format: "source"}}
	for i := 0.; i < 500; i++ {
		p.Plan.Clips = append(p.Plan.Clips, Clip{1, i, i + .417, .5, ""})
	}
	if e := p.validate(); e != nil {
		t.Fatal(e)
	}
	b := boundaries(p.Plan)
	if math.Abs(float64(b[500])-duration(p.Plan.Clips)*m.FPS) > .5 {
		t.Fatal("frame drift")
	}
	for _, v := range []Clip{{0, 0, 1, .5, ""}, {1, 0, 2, .5, ""}, {1, 0, .1, .5, ""}, {1, -1, 0, .5, ""}, {1, 600, 601, .5, ""}, {1, 0, .4, 2, ""}} {
		p.Plan.Clips[0] = v
		if p.validate() == nil {
			t.Fatalf("accepted %+v", v)
		}
	}
}
func TestLocalOnly(t *testing.T) {
	for _, endpoint := range []string{"https://example.com/v1", "http://127.0.0.1.example.org", "http://127.0.0.1@192.0.2.1/"} {
		if (Model{endpoint, mlxID}).valid() == nil {
			t.Fatal(endpoint)
		}
	}
	var called atomic.Bool
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called.Store(true) }))
	defer dest.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, dest.URL, 307) }))
	defer srv.Close()
	if (Model{srv.URL, mlxID}).check(context.Background()) == nil || called.Load() {
		t.Fatal("followed redirect")
	}
}
func TestPlanWithLocalServer(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip(e)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "silent film.mp4")
	ctx := context.Background()
	if err := ff(ctx, "-f", "lavfi", "-i", "color=c=red:d=5:s=320x180", "-f", "lavfi", "-i", "color=c=blue:d=5:s=320x180", "-filter_complex", "[0][1]concat=n=2:v=1:a=0", "-c:v", "libx264", path); err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			fmt.Fprintf(w, `{"data":[{"id":%q}]}`, mlxID)
			return
		}
		data, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(data), mlxID) {
			t.Error("wrong model")
		}
		var answer string
		switch {
		case strings.Contains(string(data), "data:image/jpeg;base64,"):
			if attempts.Add(1) == 1 {
				answer = `{"notes":[]}`
			} else {
				answer = `{"notes":[{"id":1,"score":10,"description":"Red","focus":0.5},{"id":2,"score":4,"description":"Blue","focus":0.5}]}`
			}
		case strings.Contains(string(data), "pre-timed"):
			answer = `{"title":"Color","summary":"A red frame","option":1}`
		default:
			answer = `{"title":"Color","summary":"A red frame","picks":[{"id":1,"why":"Red"}]}`
		}
		json.NewEncoder(w).Encode(obj{"choices": []obj{{"message": obj{"content": "<think>ignored</think>" + answer}}}})
	}))
	defer server.Close()
	job := Job{filepath.Join(dir, "project"), func(string, float64) {}}
	model := Model{server.URL + "/v1", mlxID}
	p, e := job.plan(ctx, path, Options{Brief: "red", Target: 5}, model)
	if e != nil {
		t.Fatal(e)
	}
	if attempts.Load() != 2 || len(p.Plan.Clips) != 1 || p.Plan.Clips[0].ID != 1 {
		t.Fatalf("%+v", p.Plan)
	}
	if _, e = job.plan(ctx, path, Options{Target: 5}, model); e == nil {
		t.Fatal("overwrote a project")
	}
	if e = job.watch(ctx, model, &p.Scan, "red"); e != nil || attempts.Load() != 2 {
		t.Fatal("missed cache", e)
	}
	st := studio{ctx: ctx, project: p, dir: job.Dir}
	ui := httptest.NewServer(st.handler())
	defer ui.Close()
	req, _ := http.NewRequest("GET", ui.URL+"/original", nil)
	req.Header.Set("Range", "bytes=0-3")
	res, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 206 {
		t.Fatal("video seeking failed")
	}
	for _, url := range []string{"/", "/frame/1", "/editor.js", "/style.css"} {
		res, e = http.Get(ui.URL + url)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(url, res.Status)
		}
	}
	files, _ := os.ReadDir(job.Dir)
	if slices.ContainsFunc(files, func(f os.DirEntry) bool { return strings.HasPrefix(f.Name(), ".scan-") }) {
		t.Fatal("left scratch media behind")
	}
	if e = os.WriteFile(path, nil, 0600); e != nil {
		t.Fatal(e)
	}
	if p.checkSource(ctx) == nil {
		t.Fatal("accepted a changed movie")
	}
}
