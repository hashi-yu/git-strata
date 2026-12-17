package gitscan

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hashi-yu/git-strata/internal/model"
)

// repo is a throwaway repository with controlled commit dates.
type repo struct {
	t   *testing.T
	cfg model.Config
}

func newRepo(t *testing.T) repo {
	cfg := model.DefaultConfig()
	cfg.Repo = t.TempDir()
	return repo{t, cfg}
}

func (r repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.cfg.Repo, "-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgSign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("%v %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) write(path, contents string) {
	r.t.Helper()
	p := filepath.Join(r.cfg.Repo, path)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(contents), 0644); err != nil {
		r.t.Fatal(err)
	}
}

func (r repo) commit(date, msg string) {
	r.t.Helper()
	r.t.Setenv("GIT_AUTHOR_DATE", date+"T12:00:00Z")
	r.t.Setenv("GIT_COMMITTER_DATE", date+"T12:00:00Z")
	r.git("add", "-A")
	r.git("commit", "-m", msg)
}

func (r repo) scan() model.Snapshot {
	r.t.Helper()
	s, err := Scan(r.t.Context(), r.cfg)
	if err != nil {
		r.t.Fatal(err)
	}
	return s
}

func lines(n int) string { return strings.Repeat("line\n", n) }

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func module(t *testing.T, s model.Snapshot, name string) model.ModuleSummary {
	t.Helper()
	for _, m := range s.Modules {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no Module %q in %+v", name, s.Modules)
	return model.ModuleSummary{}
}

func TestScanFiltersAndBlames(t *testing.T) {
	r := newRepo(t)
	if _, err := Scan(t.Context(), r.cfg); err == nil {
		t.Fatal("accepted non-repo")
	}
	r.git("init", "-q")
	if _, err := Scan(t.Context(), r.cfg); err == nil {
		t.Fatal("accepted empty repo")
	}
	for _, path := range []string{"yarn.lock", "package-lock.json", "vendor/dep", "dist/compiled", "src/node_modules/lib", "code.min.js", "app.generated.ts", "ignored.tmp", "skip/x"} {
		r.write(path, "ignored\n")
	}
	r.write("unknown", "\x00binary")
	r.write("generated.go", "// @generated\n")
	r.write("large", strings.Repeat("x", 1025))
	r.write("src/a/file", "one\ntwo\nthree\n")
	r.write("src/b/file", "b\n")
	r.cfg.MaxFileKB = 1
	r.cfg.Exclude = []string{"*.tmp", "skip/"}
	r.cfg.AsOf = "2015-01-02"
	r.commit("2010-01-01", "initial")
	if s := r.scan(); s.Telemetry.EligibleFiles != 2 || len(s.Modules) != 2 || s.Modules[0].Name != "src/a" {
		t.Fatalf("%+v", s)
	}
	r.write("src/a/file", "one\ntwo updated\nthree\n")
	r.commit("2015-01-01", "format")
	revision := r.git("rev-parse", "HEAD")
	r.write("src/a/second", "x\n")
	r.write("src/a/file", "one\ntwo updated\nthree\nfour\n")
	r.commit("2015-01-02", "fix: changes")

	old := day("2010-01-01")
	if a := module(t, r.scan(), "src/a"); a.Lines[old] != 2 {
		t.Fatalf("%+v", a)
	}
	r.write(".git-blame-ignore-revs", revision+"\n")
	s := r.scan()
	a := module(t, s, "src/a")
	if !s.Telemetry.UsedIgnoreRevs || a.Lines[old] != 3 {
		t.Fatalf("ignored revision still blamed: %+v", a)
	}
	if a.Oldest.Path != "src/a/file" || !a.Oldest.Date.Equal(old.Add(12*time.Hour)) {
		t.Fatalf("%+v", a.Oldest)
	}
	if s.Telemetry.FirstDate != old || s.Telemetry.CommitCount != 3 {
		t.Fatalf("%+v", s.Telemetry)
	}
}

func TestActivityFollowsAsOf(t *testing.T) {
	r := newRepo(t)
	r.git("init", "-q")
	write := func(date, msg string, paths ...string) {
		for _, p := range paths {
			r.write(p, date+"\n")
		}
		r.commit(date, msg)
	}
	write("2024-06-01", "feat: too old", "api/x/1", "web/1", "web/2", "cli/1", "cli/2", "cli/3")
	write("2025-03-01", "feat: this year", "api/x/1")
	write("2025-10-01", "feat: this quarter", "api/x/1")
	write("2025-12-01", "fix(api): both sub-Modules", "api/x/1", "api/y/1", "web/1")
	write("2025-12-10", "fix: one", "api/y/1")
	write("2025-12-20", "feat: after the reference date", "api/x/1")
	r.cfg.AsOf = "2025-12-15"
	s := r.scan()
	if tm := s.Telemetry; tm.Commits30d != 2 || tm.Commits90d != 3 || tm.ActiveMonths12m != 3 || !tm.AsOfDate.Equal(day("2025-12-15")) {
		t.Fatalf("%+v", tm)
	}
	api := module(t, s, "api")
	if api.Commits12m != 4 || api.Commits90d != 3 || api.Commits30d != 2 || api.Fixes30d != 2 {
		t.Fatalf("a commit that touches two sub-Modules must count once: %+v", api.Summary)
	}
	got := map[string][3]int{}
	for _, c := range api.SubCells {
		got[c.Name] = [3]int{c.Commits12m, c.Commits30d, c.Fixes30d}
	}
	if want := (map[string][3]int{"x": {3, 1, 1}, "y": {2, 2, 2}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if web := module(t, s, "web"); web.Commits12m != 1 || web.Fixes30d != 1 {
		t.Fatalf("%+v", web.Summary)
	}
	if cli := module(t, s, "cli"); cli.Commits12m != 0 {
		t.Fatalf("%+v", cli.Summary)
	}
	r.cfg.AsOf = model.AsOfHead
	if got := r.scan().Telemetry; got.Commits30d != 3 || !got.AsOfDate.Equal(day("2025-12-20")) {
		t.Fatalf("%+v", got)
	}
}

func TestModuleGrid(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]int
		want  map[string]string // Module to its sub-cells
	}{
		"top level": {
			map[string]int{"api/a.go": 9, "api/b.go": 8, "web/a.ts": 9, "web/b.ts": 8, "cli/a.go": 9, "cli/b.go": 8, "README.md": 1},
			map[string]string{"api": "a.go b.go", "web": "a.ts b.ts", "cli": "a.go b.go", "(root)": "README.md"},
		},
		"dominant directory": {
			map[string]int{"src/main/a": 30, "src/main/b": 20, "src/ui/a": 40, "src/x": 5, "docs/a": 3, "tests/a": 3},
			map[string]string{"src/main": "a b", "src/ui": "a", "src": "x", "docs": "a", "tests": "a"},
		},
		"few directories zoom in": {
			map[string]int{"cmd/root.go": 50, "cmd/s1.go": 2, "cmd/s2.go": 1, "pkg/store/a.go": 30, "pkg/store/b.go": 20, "main.go": 4},
			map[string]string{"cmd/root.go": "root.go", "cmd/*": "s1.go s2.go", "pkg/store": "a.go b.go", "(root)": "main.go"},
		},
		"flat repository": {
			map[string]int{"a.c": 90, "b.c": 80, "c.c": 70, "d.h": 9, "e.h": 8, "f.h": 7, "g": 1},
			map[string]string{"a.c +2": "a.c d.h g", "b.c +1": "b.c e.h", "c.c +1": "c.c f.h"},
		},
		"one file": {map[string]int{"a.c": 3}, map[string]string{"a.c": "a.c"}},
		"deep sub-Modules open up": {
			map[string]int{"lib/core/x/a": 30, "lib/core/y/a": 25, "lib/z": 5, "web/a": 50, "cli/a": 50, "ops/a": 50},
			map[string]string{"lib": "core/x core/y z", "web": "a", "cli": "a", "ops": "a"},
		},
		"the tail is folded": {
			map[string]int{"api/a": 9, "api/b": 8, "api/c": 7, "api/d": 6, "api/e": 5, "web/a": 30, "cli/a": 30},
			map[string]string{"api": "a b c +2 more", "web": "a", "cli": "a"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.git("init", "-q")
			total := 0
			for path, n := range c.files {
				r.write(path, lines(n))
				total += n
			}
			r.commit("2025-01-01", "initial")
			got, sum := map[string]string{}, 0
			for _, m := range r.scan().Modules {
				var names []string
				cells := 0
				for _, s := range m.SubCells {
					names = append(names, s.Name)
					cells += s.TotalLines()
				}
				if cells != m.TotalLines() {
					t.Errorf("%s: cells hold %d of %d lines", m.Name, cells, m.TotalLines())
				}
				got[m.Name] = strings.Join(names, " ")
				sum += cells
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v\nwant %v", got, c.want)
			}
			if sum != total {
				t.Errorf("%d lines, want %d", sum, total)
			}
		})
	}
}

func TestSmallModulesBecomeOther(t *testing.T) {
	r := newRepo(t)
	r.git("init", "-q")
	for i := range 12 {
		r.write(fmt.Sprintf("m%02d/a", i), lines(40-i))
	}
	r.commit("2025-01-01", "initial")
	s := r.scan()
	last := s.Modules[len(s.Modules)-1]
	if len(s.Modules) != model.MaxColumns || last.Name != "other" || last.Merged != 4 || last.SubCells[0].Name != "m08" {
		t.Fatalf("%d Modules, last %+v", len(s.Modules), last)
	}
}

func TestSamplingIsDeterministic(t *testing.T) {
	r := newRepo(t)
	r.git("init", "-q")
	for i := range 30 {
		r.write(fmt.Sprintf("api/%c/%d", 'a'+i%6, i), lines(5+i%7))
		r.write(fmt.Sprintf("web/%d", i), lines(3+i%4))
		r.write(fmt.Sprintf("cli/%d", i), lines(2))
		r.commit(fmt.Sprintf("2025-01-%02d", i+1), "fix: step")
	}
	r.cfg.AsOf = "2025-02-01"
	r.cfg.MaxFiles = 40
	r.cfg.Workers = 4
	four := r.scan()
	r.cfg.Workers = 1
	one := r.scan()
	if !reflect.DeepEqual(one, four) {
		t.Fatalf("%+v vs %+v", one, four)
	}
	if one.Telemetry.ScannedFiles != 40 || one.Telemetry.EligibleFiles != 90 {
		t.Fatalf("%+v", one.Telemetry)
	}
	for _, m := range one.Modules {
		cells := 0
		for _, c := range m.SubCells {
			cells += c.TotalLines()
		}
		if cells != m.TotalLines() || m.Files != 30 {
			t.Errorf("%s: cells %d, Module %d lines, %d files", m.Name, cells, m.TotalLines(), m.Files)
		}
	}
	if n := module(t, one, "cli").TotalLines(); n != 60 { // equal files scale exactly
		t.Errorf("cli estimated at %d lines", n)
	}
	r.cfg.Exact = true
	if got := r.scan().Telemetry.ScannedFiles; got != 90 {
		t.Fatal(got)
	}
}

func TestAllocation(t *testing.T) {
	var files []*file
	for _, dir := range []struct {
		name string
		n    int
	}{{"a", 80}, {"b", 100}, {"c", 4}} {
		for i := range dir.n {
			path := fmt.Sprintf("%s/%d", dir.name, i)
			files = append(files, &file{path: path, hash: hashPath(path)})
		}
	}
	cfg := model.DefaultConfig()
	cfg.MaxFiles = 154
	groups := partition(files)
	allocate(groups, len(files), cfg)
	for i, g := range groups {
		if g.scanned != []int{70, 80, 4}[i] {
			t.Fatal(g.scanned)
		}
		for j := 1; j < len(g.files); j++ {
			if g.files[j-1].hash > g.files[j].hash {
				t.Fatal("hash order")
			}
		}
	}
}
