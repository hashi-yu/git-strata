package gitscan

import (
	"path/filepath"
	"strings"

	"github.com/hashi-yu/git-strata/internal/model"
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
