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

	"github.com/hashimoto/git-strata/internal/model"
)

func TestScan(t *testing.T) {
	c := model.DefaultConfig()
	c.Repo = t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", c.Repo, "-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgSign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path, contents string) {
		t.Helper()
		p := filepath.Join(c.Repo, path)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(date, msg string) {
		t.Setenv("GIT_AUTHOR_DATE", date+"T12:00:00Z")
		t.Setenv("GIT_COMMITTER_DATE", date+"T12:00:00Z")
		git("add", "-A")
		git("commit", "-m", msg)
	}
	scan := func() model.Snapshot {
		t.Helper()
		s, err := Scan(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, err := Scan(t.Context(), c); err == nil {
		t.Fatal("accepted non-repo")
	}
	git("init", "-q")
	if _, err := Scan(t.Context(), c); err == nil {
		t.Fatal("accepted empty repo")
	}
	for _, path := range []string{"yarn.lock", "package-lock.json", "vendor/dep", "dist/compiled", "src/node_modules/lib", "code.min.js", "app.generated.ts", "ignored.tmp", "skip/x"} {
		write(path, "ignored\n")
	}
	write("unknown", "\x00binary")
	write("large", strings.Repeat("x", 1025))
	write("src/a/file", "one\ntwo\nthree\n")
	write("src/b/file", "b\n")
	c.MaxFileKB = 1
	c.Exclude = []string{"*.tmp", "skip/"}
	commit("2010-01-01", "initial")
	if s := scan(); s.Telemetry.EligibleFiles != 2 || len(s.Modules) != 2 || s.Modules[0].Name != "src/a" {
		t.Fatalf("%+v", s)
	}
	write("src/a/file", "one\ntwo updated\nthree\n")
	commit("2015-01-01", "format")
	revision := git("rev-parse", "HEAD")
	write("src/a/second", "x\n")
	write("src/a/file", "one\ntwo updated\nthree\nfour\n")
	commit("2015-01-02", "fix: changes")
	s := scan()
	old := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
	if s.Modules[0].Lines[old] != 2 {
		t.Fatalf("%+v", s)
	}
	write(".git-blame-ignore-revs", revision+"\n")
	s = scan()
	a := s.Modules[0]
	if !s.Telemetry.UsedIgnoreRevs || a.Lines[old] != 3 || a.RecentCommits != 2 || a.RecentFixes != 1 || s.Modules[1].RecentCommits != 0 || s.Telemetry.RecentCommits != 2 {
		t.Fatalf("%+v", s)
	}
	for i := range 8 {
		write(fmt.Sprintf("src/b/%d", i), "b\n")
	}
	commit("2016-01-01", "more")
	c.MaxFiles = 3
	one := scan()
	c.Workers = 1
	two := scan()
	if !reflect.DeepEqual(one, two) || one.Telemetry.ScannedFiles != 3 || one.Modules[1].ScannedFiles != 2 {
		t.Fatalf("%+v vs %+v", one, two)
	}
	sum := 0
	for _, n := range one.Modules[1].Lines {
		sum += n
	}
	if sum != 9 {
		t.Fatalf("scaled total %d", sum)
	}
	c.Exact = true
	if got := scan().Telemetry.ScannedFiles; got != 11 {
		t.Fatal(got)
	}
}

func TestAllocation(t *testing.T) {
	var files []file
	for _, dir := range []struct {
		name string
		n    int
	}{{"a", 80}, {"b", 100}, {"c", 4}} {
		for i := range dir.n {
			path := fmt.Sprintf("%s/%d", dir.name, i)
			files = append(files, file{path: path, hash: hashPath(path)})
		}
	}
	cfg := model.DefaultConfig()
	cfg.MaxFiles = 154
	for i, g := range stratify(files, cfg) {
		if g.ScannedFiles != []int{70, 80, 4}[i] {
			t.Fatal(g.ScannedFiles)
		}
		for j := 1; j < len(g.files); j++ {
			if g.files[j-1].hash > g.files[j].hash {
				t.Fatal("hash order")
			}
		}
	}
}
