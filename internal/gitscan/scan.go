package gitscan

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hashi-yu/git-strata/internal/model"
)

type repository struct {
	ctx  context.Context
	root string
	head string
}

func (r repository) command(args ...string) *exec.Cmd {
	return exec.CommandContext(r.ctx, "git", append([]string{"-C", r.root, "--no-optional-locks"}, args...)...)
}

func (r repository) git(args ...string) ([]byte, error) {
	out, err := r.command(args...).Output()
	if r.ctx.Err() != nil {
		return nil, r.ctx.Err()
	}
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("git %s: %s", args[0], bytes.TrimSpace(e.Stderr))
	}
	return out, err
}

func (r repository) eligible(cfg model.Config) ([]*file, error) {
	out, err := r.git("ls-tree", "-r", "-l", "-z", r.head)
	if err != nil {
		return nil, err
	}
	var files []*file
	var ids strings.Builder
	for rec := range bytes.SplitSeq(out, []byte{0}) {
		meta, name, ok := bytes.Cut(rec, []byte{'\t'})
		if !ok {
			continue
		}
		fields := strings.Fields(string(meta))
		if fields[1] != "blob" || fields[0] == "120000" {
			continue
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			return nil, err
		}
		path := string(name)
		if shouldSkip(path, size, cfg) {
			continue
		}
		files = append(files, &file{path: path, oid: fields[2], size: size, hash: hashPath(path)})
		ids.WriteString(fields[2] + "\n")
	}
	// Check committed contents before allocation, including extensionless binaries.
	cmd := r.command("cat-file", "--batch")
	cmd.Stdin = strings.NewReader(ids.String())
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(pipe)
	kept := files[:0]
	for _, f := range files {
		header, e := reader.ReadString('\n')
		if e != nil || header != fmt.Sprintf("%s blob %d\n", f.oid, f.size) {
			err = fmt.Errorf("cannot read blob %q", f.path)
			break
		}
		data := make([]byte, f.size+1)
		if _, err = io.ReadFull(reader, data); err != nil {
			break
		}
		prefix := bytes.ToLower(data[:min(len(data), 2048)])
		generated := bytes.Contains(prefix, []byte("@generated")) ||
			(bytes.Contains(prefix, []byte("code generated")) && bytes.Contains(prefix, []byte("do not edit")))
		if !generated && bytes.IndexByte(data, 0) < 0 {
			kept = append(kept, f)
		}
	}
	if err != nil {
		pipe.Close()
		cmd.Wait()
		return nil, err
	}
	return kept, cmd.Wait()
}

// blame counts f's surviving lines per author day.
func (r repository) blame(f *file, ignore bool) error {
	args := []string{"blame", "--porcelain", "-w"}
	if ignore {
		args = append(args, "--ignore-revs-file", ".git-blame-ignore-revs")
	}
	out, err := r.git(append(args, r.head, "--", f.path)...)
	if err != nil {
		return fmt.Errorf("%q: %w", f.path, err)
	}
	dates := map[string]time.Time{}
	f.lines = map[time.Time]int{}
	var sha string
	for line := range bytes.SplitSeq(out, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		if sha == "" {
			key, _, _ := bytes.Cut(line, []byte(" "))
			sha = string(key)
			continue
		}
		if ts, ok := bytes.CutPrefix(line, []byte("author-time ")); ok {
			n, err := strconv.ParseInt(string(ts), 10, 64)
			if err != nil {
				return err
			}
			dates[sha] = time.Unix(n, 0).UTC()
		}
		if line[0] == '\t' {
			at, ok := dates[sha]
			if !ok {
				return fmt.Errorf("missing author time for %s", sha)
			}
			f.lines[model.Day(at)]++
			if f.oldest.IsZero() || at.Before(f.oldest) {
				f.oldest = at
			}
			sha = ""
		}
	}
	return nil
}

func (r repository) measure(groups []*group, workers int, ignore bool) error {
	jobs := make(chan *file)
	ctx, cancel := context.WithCancelCause(r.ctx)
	defer cancel(nil)
	r.ctx = ctx
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				if err := r.blame(f, ignore); err != nil {
					cancel(err)
					return
				}
			}
		}()
	}
send:
	for _, g := range groups {
		for _, f := range g.files[:g.scanned] {
			select {
			case jobs <- f:
			case <-ctx.Done():
				break send
			}
		}
	}
	close(jobs)
	wg.Wait()
	return context.Cause(ctx)
}

// history reads the past year in one pass and tells every file which commits touched it.
func (r repository) history(files []*file, asOf time.Time) ([]commit, error) {
	paths := make(map[string]*file, len(files))
	for _, f := range files {
		paths[f.path] = f
	}
	since := asOf.AddDate(0, 0, -365)
	out, err := r.git("log", "--no-show-signature", "--since="+since.Format(time.RFC3339), "--format=%x00%ct|%s", "--name-only", "-z", "--no-renames", r.head)
	if err != nil {
		return nil, err
	}
	var commits []commit
	// Each commit starts with an empty NUL-delimited record and its header.
	// Git inserts one newline before the first path.
	var header, first, counted bool
	for rec := range bytes.SplitSeq(out, []byte{0}) {
		if header {
			header = false
			first = true
			ts, subject, _ := strings.Cut(string(rec), "|")
			n, err := strconv.ParseInt(ts, 10, 64)
			if err != nil {
				return nil, err
			}
			age := int(asOf.Sub(model.Day(time.Unix(n, 0))).Hours() / 24)
			if counted = age >= 0 && age < 365; counted {
				subject = strings.ToLower(subject)
				fix := strings.HasPrefix(subject, "fix:") || strings.HasPrefix(subject, "fix(") && strings.Contains(subject, "):")
				commits = append(commits, commit{age, fix})
			}
			continue
		}
		if len(rec) == 0 {
			header = true
			continue
		}
		if first {
			rec = bytes.TrimPrefix(rec, []byte{'\n'})
			first = false
		}
		if f := paths[string(rec)]; f != nil && counted {
			f.commits = append(f.commits, len(commits)-1)
		}
	}
	return commits, nil
}

// lifetime returns the commit count and the earliest author day.
func (r repository) lifetime() (int, time.Time, error) {
	out, err := r.git("log", "--no-show-signature", "--format=%at", r.head)
	if err != nil {
		return 0, time.Time{}, err
	}
	stamps := strings.Fields(string(out))
	var first int64
	for i, s := range stamps {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, time.Time{}, err
		}
		if i == 0 || n < first {
			first = n
		}
	}
	return len(stamps), model.Day(time.Unix(first, 0)), nil
}

func Scan(ctx context.Context, cfg model.Config) (s model.Snapshot, err error) {
	r := repository{ctx: ctx, root: cfg.Repo}
	root, err := r.git("rev-parse", "--show-toplevel")
	if err != nil {
		return s, fmt.Errorf("not a Git working tree: %w", err)
	}
	r.root = strings.TrimSuffix(string(root), "\n")
	s.RepoName = filepath.Base(r.root)
	head, err := r.git("show", "--no-show-signature", "-s", "--format=%H %ct", "HEAD")
	if err != nil {
		return s, fmt.Errorf("no HEAD commit (empty repository?): %w", err)
	}
	fields := strings.Fields(string(head))
	r.head = fields[0]
	ts, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return s, err
	}
	t := &s.Telemetry
	t.HeadDate = time.Unix(ts, 0).UTC()
	t.HeadSHA = r.head[:8]
	if t.AsOfDate, err = cfg.AsOf.Resolve(time.Now(), t.HeadDate); err != nil {
		return s, err
	}
	if t.CommitCount, t.FirstDate, err = r.lifetime(); err != nil {
		return s, err
	}
	files, err := r.eligible(cfg)
	if err != nil {
		return s, err
	}
	t.EligibleFiles = len(files)
	groups := partition(files)
	allocate(groups, len(files), cfg)
	info, err := os.Lstat(filepath.Join(r.root, ".git-blame-ignore-revs"))
	if err != nil && !os.IsNotExist(err) {
		return s, err
	}
	t.UsedIgnoreRevs = err == nil && info.Mode().IsRegular()
	if err = r.measure(groups, cfg.Workers, t.UsedIgnoreRevs); err != nil {
		return s, err
	}
	commits, err := r.history(files, t.AsOfDate)
	if err != nil {
		return s, err
	}
	var months [12]bool
	for _, c := range commits {
		if c.age < 30 {
			t.Commits30d++
		}
		if c.age < 91 {
			t.Commits90d++
		}
		months[c.age*12/365] = true
	}
	for _, active := range months {
		if active {
			t.ActiveMonths12m++
		}
	}
	for _, g := range groups {
		t.ScannedFiles += g.scanned
	}
	s.Modules = modules(groups, tally{commits: commits, seen: make([]int, len(commits))})
	if len(s.Modules) == 0 {
		return s, fmt.Errorf("no scannable lines at HEAD")
	}
	return s, nil
}
