package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	var out, stderr bytes.Buffer
	invoke := func(code int, args ...string) string {
		t.Helper()
		out.Reset()
		stderr.Reset()
		if got := run(args, &out, &stderr); got != code || (code != 0 && stderr.Len() == 0) {
			t.Fatalf("%v: got %d, want %d, stderr %q", args, got, code, stderr.String())
		}
		return out.String()
	}
	invoke(2, "--theme", "invalid")
	invoke(2, "--as-of", "yesterday")
	invoke(2, "--workers", "0")
	invoke(1, "--repo", dir)
	if !strings.Contains(invoke(0, "--version"), "v0.1.0") {
		t.Fatal(out.String())
	}
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("one\ntwo\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgSign=false", "commit", "-m", "first"}} {
		if b, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	args := []string{"--repo", dir, "--as-of", "head", "--theme", "atlas", "--width", "800", "--exclude", "a.*", "--exclude", "b.txt", "--title", "A&B", "--no-landmarks"}
	svg := invoke(0, args...)
	if !strings.Contains(svg, "A&amp;B") || !strings.Contains(svg, "2 surviving lines") || !strings.Contains(svg, `width="800"`) || strings.Contains(svg, "diorama-") {
		t.Fatal(svg)
	}
	dormant := invoke(0, "--repo", dir, "--as-of", "2100-01-01")
	if !strings.Contains(dormant, "ARID BADLANDS") || !strings.Contains(dormant, "as of 2100-01-01") {
		t.Fatal("--as-of did not move the reference date")
	}
	if head := invoke(0, "--repo", dir, "--as-of", "head"); !strings.Contains(head, "YOUNG MEADOW") {
		t.Fatal("--as-of head did not pin the reference date")
	}
	path := filepath.Join(dir, "out.svg")
	for _, flag := range []string{"-o", "--output"} {
		if invoke(0, append(args, flag, path)...) != "" {
			t.Fatal("unexpected stdout")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != svg {
			t.Fatal("file output mismatch", err)
		}
	}
}
