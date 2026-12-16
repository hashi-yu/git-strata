package gitscan

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hashimoto/git-strata/internal/model"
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

func (r repository) eligible(cfg model.Config) ([]file, error) {
	out, err := r.git("ls-tree", "-r", "-l", "-z", r.head)
	if err != nil {
		return nil, err
	}
	var files []file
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
		files = append(files, file{path, fields[2], size, hashPath(path)})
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

func (r repository) blame(path string, ignore bool) (map[time.Time]int, error) {
	args := []string{"blame", "--porcelain", "-w"}
	if ignore {
		args = append(args, "--ignore-revs-file", ".git-blame-ignore-revs")
	}
	out, err := r.git(append(args, r.head, "--", path)...)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", path, err)
	}
	dates := map[string]time.Time{}
	lines := map[time.Time]int{}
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
				return nil, err
			}
			dates[sha] = time.Unix(n, 0).UTC().Truncate(24 * time.Hour)
		}
		if line[0] == '\t' {
			day, ok := dates[sha]
			if !ok {
				return nil, fmt.Errorf("missing author time for %s", sha)
			}
			lines[day]++
			sha = ""
		}
	}
	return lines, nil
}

func (r repository) measure(groups []*group, cfg model.Config, ignore bool) error {
	type job struct {
		g *group
		f file
	}
	jobs := make(chan job)
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	r.ctx = ctx
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	total := 0
	for _, g := range groups {
		total += g.ScannedFiles
	}
	for range min(cfg.Workers, total) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				lines, err := r.blame(j.f.path, ignore)
				mu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
						cancel()
					}
					mu.Unlock()
					return
				}
				g := j.g
				g.sampledBytes += j.f.size
				for day, n := range lines {
					g.Lines[day] += n
					if g.Fossil.Path == "" || day.Before(g.Fossil.Date) || day.Equal(g.Fossil.Date) && j.f.path < g.Fossil.Path {
						g.Fossil = model.FossilCandidate{Path: j.f.path, Date: day}
					}
				}
				mu.Unlock()
			}
		}()
	}
send:
	for _, g := range groups {
		for _, f := range g.files[:g.ScannedFiles] {
			select {
			case jobs <- job{g, f}:
			case <-ctx.Done():
				break send
			}
		}
	}
	close(jobs)
	wg.Wait()
	return firstErr
}

func (r repository) activity(s *model.Snapshot, groups []*group, days int) error {
	paths := map[string]*group{}
	for _, g := range groups {
		for _, f := range g.files {
			paths[f.path] = g
		}
	}
	since := s.Telemetry.HeadDate.AddDate(0, 0, -days)
	out, err := r.git("log", "--no-show-signature", "--since="+since.Format(time.RFC3339), "--format=%x00%s", "--name-only", "-z", "--no-renames", r.head)
	if err != nil {
		return err
	}
	seen := map[*group]bool{}
	// Each commit starts with an empty NUL-delimited record and its subject.
	// Git inserts one newline before the first path.
	var subject, fix, first bool
	for rec := range bytes.SplitSeq(out, []byte{0}) {
		if subject {
			subject = false
			first = true
			clear(seen)
			msg := strings.ToLower(string(rec))
			fix = strings.HasPrefix(msg, "fix:") || strings.HasPrefix(msg, "fix(") && strings.Contains(msg, "):")
			s.Telemetry.RecentCommits++
			continue
		}
		if len(rec) == 0 {
			subject = true
			continue
		}
		if first {
			rec = bytes.TrimPrefix(rec, []byte{'\n'})
			first = false
		}
		if g := paths[string(rec)]; g != nil && !seen[g] {
			seen[g] = true
			g.RecentCommits++
			if fix {
				g.RecentFixes++
			}
		}
	}
	return nil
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
	count, err := r.git("rev-list", "--count", r.head)
	if err != nil {
		return s, err
	}
	t.CommitCount, err = strconv.Atoi(strings.TrimSpace(string(count)))
	if err != nil {
		return s, err
	}
	files, err := r.eligible(cfg)
	if err != nil {
		return s, err
	}
	t.EligibleFiles = len(files)
	groups := stratify(files, cfg)
	info, err := os.Lstat(filepath.Join(r.root, ".git-blame-ignore-revs"))
	if err != nil && !os.IsNotExist(err) {
		return s, err
	}
	t.UsedIgnoreRevs = err == nil && info.Mode().IsRegular()
	if err = r.measure(groups, cfg, t.UsedIgnoreRevs); err != nil {
		return s, err
	}
	if err = r.activity(&s, groups, cfg.WindowDays); err != nil {
		return s, err
	}
	for _, g := range groups {
		if len(g.Lines) == 0 {
			continue
		}
		t.ScannedFiles += g.ScannedFiles
		// Round cumulative counts so daily rounding cannot inflate module totals.
		scale := float64(g.bytes) / float64(g.sampledBytes)
		raw, scaled := 0, 0
		for _, d := range slices.SortedFunc(maps.Keys(g.Lines), time.Time.Compare) {
			raw += g.Lines[d]
			next := int(math.Round(float64(raw) * scale))
			g.Lines[d] = next - scaled
			scaled = next
		}
		s.Modules = append(s.Modules, g.ModuleSummary)
	}
	if len(s.Modules) == 0 {
		return s, fmt.Errorf("no scannable lines at HEAD")
	}
	return s, nil
}
