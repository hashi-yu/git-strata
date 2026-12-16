package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/hashimoto/git-strata/internal/geology"
	"github.com/hashimoto/git-strata/internal/gitscan"
	"github.com/hashimoto/git-strata/internal/model"
	"github.com/hashimoto/git-strata/internal/svgrender"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	cfg := model.DefaultConfig()
	f := flag.NewFlagSet("git-strata", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.StringVar(&cfg.Repo, "repo", cfg.Repo, "Git working tree")
	f.StringVar(&cfg.Output, "output", "", "SVG path (default stdout)")
	f.StringVar(&cfg.Output, "o", "", "alias for --output")
	f.StringVar(&cfg.Title, "title", "", "override repository title")
	theme := f.String("theme", string(cfg.Theme), "earth, obsidian or atlas")
	scale := f.String("scale", string(cfg.Scale), "elevation or stratigraphic")
	order := f.String("order", string(cfg.Order), "size, oldest or name")
	buckets := f.String("buckets", string(cfg.Buckets), "auto, year, quarter, month or week")
	minimal := f.Bool("no-landmarks", false, "render a minimal section")
	version := f.Bool("version", false, "print version")
	f.BoolVar(&cfg.Exact, "exact", false, "blame every eligible file")
	f.IntVar(&cfg.MaxFiles, "max-files", cfg.MaxFiles, "sampling budget (0 disables sampling)")
	f.IntVar(&cfg.Workers, "workers", cfg.Workers, "parallel blame processes")
	f.IntVar(&cfg.MaxFileKB, "max-kb", cfg.MaxFileKB, "maximum file size in KiB")
	f.IntVar(&cfg.WindowDays, "window-days", cfg.WindowDays, "activity window ending at HEAD")
	f.IntVar(&cfg.Width, "width", cfg.Width, "SVG width in pixels")
	f.Func("exclude", "path glob or substring (repeatable)", func(s string) error {
		if s == "" {
			return fmt.Errorf("empty pattern")
		}
		cfg.Exclude = append(cfg.Exclude, s)
		return nil
	})
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if f.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", f.Arg(0))
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, "git-strata v0.1.0")
		return 0
	}
	cfg.Theme = model.ThemeName(*theme)
	cfg.Order = model.SortOrder(*order)
	cfg.Scale = model.ScaleMode(*scale)
	cfg.Buckets = model.BucketMode(*buckets)
	if *minimal {
		cfg.Diorama = model.DioramaMinimal
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(stderr, "git-strata:", err)
		return 2
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	snap, err := gitscan.Scan(ctx, cfg)
	if err == nil {
		svg := svgrender.Render(geology.BuildPlan(snap, cfg))
		if cfg.Output == "" || cfg.Output == "-" {
			_, err = io.WriteString(stdout, svg)
		} else {
			err = os.WriteFile(cfg.Output, []byte(svg), 0644)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "git-strata:", err)
		return 1
	}
	return 0
}
