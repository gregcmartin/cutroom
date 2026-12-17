package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	if runtime.GOOS != "darwin" {
		for _, name := range []string{"whisper-cli", "llama-server", "ffmpeg"} {
			dir := filepath.Join(home(), "tools", name)
			if name == "ffmpeg" {
				dir = filepath.Join(dir, "bin")
			}
			if _, e := os.Stat(dir); e == nil {
				os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
		}
	}
	if runtime.GOOS == "darwin" {
		os.Setenv("PATH", os.Getenv("PATH")+":/opt/homebrew/bin:/usr/local/bin")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && err != flag.ErrHelp {
		fmt.Fprintln(os.Stderr, "Cutroom:", err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return desktop(ctx, "")
	}
	log := func(s string, p float64) { fmt.Fprintf(os.Stderr, "%3.0f%%  %s\n", p*100, s) }
	model := localModel()
	switch args[0] {
	case "setup":
		return setup(ctx, log)
	case "doctor":
		for _, tool := range []string{"ffmpeg", "ffprobe"} {
			if _, err := cmd(ctx, tool, "-version"); err != nil {
				return err
			}
		}
		if defaultVoice() != "off" {
			if _, err := os.Stat(defaultVoice()); err != nil {
				return err
			}
			if _, err := cmd(ctx, "whisper-cli", "-h"); err != nil {
				return err
			}
		}
		t := time.Now()
		stop, e := model.start(ctx)
		if e != nil {
			return e
		}
		defer stop()
		if e = model.visionTest(ctx); e != nil {
			return e
		}
		fmt.Printf("%s · vision passed in %.1fs\n", model.ID, time.Since(t).Seconds())
		return nil
	case "studio":
		path := ""
		if len(args) > 1 {
			path = args[1]
		}
		return desktop(ctx, path)
	case "edit", "plan", "render":
		fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
		var o Options
		fs.StringVar(&o.Brief, "brief", story, "editorial brief")
		fs.Float64Var(&o.Target, "seconds", 0, "target length (0 for automatic)")
		fs.StringVar(&o.Whisper, "whisper", defaultVoice(), "whisper.cpp model path or off")
		dir := fs.String("out", "", "new project directory")
		format := fs.String("format", "", "source, portrait or square")
		music := fs.String("music", "", "soundtrack file")
		noCaps := fs.Bool("no-captions", false, "omit subtitles")
		if e := fs.Parse(args[1:]); e != nil {
			return e
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: cutroom %s [options] <movie or project directory>", args[0])
		}
		path, e := filepath.Abs(fs.Arg(0))
		if e != nil {
			return e
		}
		if args[0] == "render" {
			*dir = path
		} else if *dir == "" {
			*dir = projectDir(filepath.Join(filepath.Dir(path), "Cutroom"), path, o)
		}
		j := Job{*dir, log}
		var p Project
		if args[0] == "render" {
			p, e = j.load()
		} else {
			p, e = j.plan(ctx, path, o, model)
		}
		if e != nil {
			return e
		}
		if *format != "" {
			p.Finish.Format = *format
		}
		if *music != "" {
			p.Finish.Music, e = filepath.Abs(*music)
			if e != nil {
				return e
			}
		}
		if *noCaps {
			p.Finish.Captions = false
		}
		if e = p.validate(); e != nil {
			return e
		}
		if args[0] != "render" {
			if e = write(j.file("project.json"), p); e != nil {
				return e
			}
		}
		fmt.Printf("%s · %.2fs · %d clips\n%s\n", p.Plan.Title, duration(p.Plan.Clips), len(p.Plan.Clips), j.Dir)
		if args[0] == "plan" {
			return nil
		}
		file, q, e := j.render(ctx, p)
		if e != nil {
			return e
		}
		fmt.Printf("%s · %s LUFS\n", file, q.LUFS)
		for _, w := range q.Warnings {
			fmt.Println("Review:", w)
		}
		return nil
	default:
		fmt.Println("Cutroom · local film editor\n  studio [project directory]\n  setup | doctor\n  edit [options] movie\n  plan [options] movie\n  render [options] project-directory\nUse edit -h for options.")
	}
	return nil
}
