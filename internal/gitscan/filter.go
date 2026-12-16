package gitscan

import (
	"cmp"
	"hash/fnv"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hashimoto/git-strata/internal/model"
)

var skipBaseNames = map[string]bool{
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"go.sum":            true,
	"bun.lockb":         true,
	"shrinkwrap.yaml":   true,
	".ds_store":         true,
}

var skipExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".ico": true, ".icns": true, ".svg": true, ".avif": true, ".bmp": true,
	".psd": true, ".pdf": true, ".zip": true, ".tar": true, ".gz": true,
	".tgz": true, ".xz": true, ".7z": true, ".woff": true, ".woff2": true,
	".ttf": true, ".otf": true, ".eot": true, ".mp3": true, ".mp4": true,
	".mov": true, ".webm": true, ".wav": true, ".ogg": true, ".exe": true,
	".dll": true, ".so": true, ".dylib": true, ".a": true, ".o": true,
	".bin": true, ".dmg": true, ".pkg": true, ".sqlite": true, ".db": true,
	".jar": true, ".wasm": true, ".map": true, ".snap": true, ".lottie": true,
}

var skipDirPrefixes = []string{
	"node_modules/", "vendor/", "dist/", "build/", "out/", ".next/",
	"target/", "coverage/", "third_party/", "pods/",
}

func shouldSkip(path string, size int64, cfg model.Config) bool {
	if size <= 0 || (size-1)/1024 >= int64(cfg.MaxFileKB) {
		return true
	}
	for _, pattern := range cfg.Exclude {
		if ok, _ := filepath.Match(pattern, path); ok || strings.Contains(path, pattern) {
			return true
		}
		if ok, _ := filepath.Match(pattern, filepath.Base(path)); ok {
			return true
		}
	}
	lower := strings.ToLower(path)
	for _, p := range skipDirPrefixes {
		if strings.HasPrefix(lower, p) || strings.Contains(lower, "/"+p) {
			return true
		}
	}
	base := filepath.Base(lower)
	if skipBaseNames[base] || base == ".git-blame-ignore-revs" || strings.Contains(base, ".min.") || strings.Contains(base, ".generated.") {
		return true
	}
	for _, suffix := range []string{".lock", ".bundle.js", ".pb.go", ".gen.go"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return skipExts[filepath.Ext(base)]
}

func firstLevel(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 1 {
		return "(root)"
	}
	return parts[0]
}

func moduleDir(path string, expandSet map[string]bool) string {
	parts := strings.Split(path, "/")
	if len(parts) == 1 {
		return "(root)"
	}
	if expandSet[parts[0]] && len(parts) >= 3 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

func hashPath(p string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(p))
	return h.Sum64()
}

type file struct {
	path string
	oid  string
	size int64
	hash uint64
}

type group struct {
	model.ModuleSummary
	files               []file
	bytes, sampledBytes int64
}

func stratify(files []file, cfg model.Config) []*group {
	counts := map[string]int{}
	for _, f := range files {
		counts[firstLevel(f.path)]++
	}
	expand := map[string]bool{}
	for name, n := range counts {
		expand[name] = n*5 > len(files)*2
	}
	groups := map[string]*group{}
	for _, f := range files {
		name := moduleDir(f.path, expand)
		g := groups[name]
		if g == nil {
			g = &group{ModuleSummary: model.ModuleSummary{Name: name, Lines: map[time.Time]int{}}}
			groups[name] = g
		}
		g.files = append(g.files, f)
		g.Files++
		g.bytes += f.size
	}
	ordered := make([]*group, 0, len(groups))
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		ordered = append(ordered, groups[name])
	}
	if cfg.Exact || cfg.MaxFiles == 0 || len(files) <= cfg.MaxFiles {
		for _, g := range ordered {
			g.ScannedFiles = g.Files
		}
		return ordered
	}
	// Distribute the floor in rounds so a tight budget is still a hard cap.
	left := cfg.MaxFiles
	priority := slices.Clone(ordered)
	slices.SortStableFunc(priority, func(a, b *group) int { return cmp.Compare(b.Files, a.Files) })
	for range 60 {
		for _, g := range priority {
			if left > 0 && g.ScannedFiles < g.Files {
				g.ScannedFiles++
				left--
			}
		}
	}
	pool := len(files) - cfg.MaxFiles + left
	for _, g := range ordered {
		n := g.Files - g.ScannedFiles
		if pool > 0 {
			extra := int(int64(left) * int64(n) / int64(pool))
			g.ScannedFiles += extra
			left -= extra
			pool -= n
		}
		slices.SortFunc(g.files, func(a, b file) int { return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.path, b.path)) })
	}
	return ordered
}
