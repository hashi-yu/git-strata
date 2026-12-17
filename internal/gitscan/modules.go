package gitscan

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/hashi-yu/git-strata/internal/model"
)

const rootModule = "(root)"

type file struct {
	path    string
	oid     string
	size    int64
	hash    uint64
	lines   map[time.Time]int // UTC author day; nil when not scanned
	oldest  time.Time
	commits []int // indexes into the past year's history
}

func hashPath(p string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(p))
	return h.Sum64()
}

func lineCount(files []*file) int {
	n := 0
	for _, f := range files {
		for _, v := range f.lines {
			n += v
		}
	}
	return n
}

// group is one Module candidate and one sampling stratum.
type group struct {
	name    string
	files   []*file
	scanned int
}

// partition splits the repository into Modules before anything is blamed.
func partition(files []*file) []*group {
	counts := map[string]int{}
	weight := map[string]int64{}
	var bytes int64
	for _, f := range files {
		dir, _, nested := strings.Cut(f.path, "/")
		if !nested {
			dir = rootModule
		}
		counts[dir]++
		weight[dir] += f.size
		bytes += f.size
	}
	dirs := len(counts)
	if counts[rootModule] > 0 {
		dirs--
	}
	// A dominant directory holds over 40% of the files and of the bytes, so a
	// heap of tiny examples or signatures stays one Module.
	dominant := func(dir string) bool {
		return counts[dir]*5 > len(files)*2 && weight[dir]*5 > bytes*2
	}
	names := map[*file]string{}
	switch {
	case dirs == 0:
		names = flat(files)
	case dirs < 3:
		names = zoom(files, bytes)
	default:
		for _, f := range files {
			parts := strings.Split(f.path, "/")
			switch {
			case len(parts) == 1:
				names[f] = rootModule
			case len(parts) >= 3 && dominant(parts[0]):
				names[f] = parts[0] + "/" + parts[1]
			default:
				names[f] = parts[0]
			}
		}
	}
	groups := map[string]*group{}
	for _, f := range files {
		g := groups[names[f]]
		if g == nil {
			g = &group{name: names[f]}
			groups[names[f]] = g
		}
		g.files = append(g.files, f)
	}
	ordered := make([]*group, 0, len(groups))
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		ordered = append(ordered, groups[name])
	}
	return ordered
}

// flat deals the files of a repository without directories into a grid, largest first.
func flat(files []*file) map[*file]string {
	bySize := slices.Clone(files)
	slices.SortFunc(bySize, func(a, b *file) int {
		return cmp.Or(cmp.Compare(b.size, a.size), cmp.Compare(a.path, b.path))
	})
	width := len(files)
	if width > 6 {
		width = min((width+2)/3, model.MaxColumns-1)
	}
	names := map[*file]string{}
	for i, f := range bySize {
		name := bySize[i%width].path
		if more := (len(files) - 1 - i%width) / width; more > 0 {
			name = fmt.Sprintf("%s +%d", name, more)
		}
		names[f] = name
	}
	return names
}

// zoom uses second-level directories and large files when there are too few
// top-level directories to form a landscape.
func zoom(files []*file, bytes int64) map[*file]string {
	names := map[*file]string{}
	small := map[string][]*file{}
	for _, f := range files {
		parts := strings.Split(f.path, "/")
		switch {
		case len(parts) == 1:
			names[f] = rootModule
		case len(parts) > 2:
			names[f] = parts[0] + "/" + parts[1]
		case float64(f.size) >= .045*float64(bytes):
			names[f] = f.path
		default:
			small[parts[0]] = append(small[parts[0]], f)
		}
	}
	for dir, rest := range small {
		for _, f := range rest {
			names[f] = dir + "/*"
			if len(rest) == 1 {
				names[f] = f.path
			}
		}
	}
	return names
}

// allocate spreads the sampling budget over the groups.
func allocate(groups []*group, total int, cfg model.Config) {
	if cfg.Exact || cfg.MaxFiles == 0 || total <= cfg.MaxFiles {
		for _, g := range groups {
			g.scanned = len(g.files)
		}
		return
	}
	// Distribute the floor in rounds so a tight budget is still a hard cap.
	left := cfg.MaxFiles
	priority := slices.Clone(groups)
	slices.SortStableFunc(priority, func(a, b *group) int { return cmp.Compare(len(b.files), len(a.files)) })
	for range 60 {
		for _, g := range priority {
			if left > 0 && g.scanned < len(g.files) {
				g.scanned++
				left--
			}
		}
	}
	pool := total - cfg.MaxFiles + left
	for _, g := range groups {
		n := len(g.files) - g.scanned
		if pool > 0 {
			extra := int(int64(left) * int64(n) / int64(pool))
			g.scanned += extra
			left -= extra
			pool -= n
		}
		slices.SortFunc(g.files, func(a, b *file) int { return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.path, b.path)) })
	}
}

// scale estimates the unsampled lines of a group from its bytes. It rounds the
// running total, so per-file and per-day counts still add up to the Module.
func (g *group) scale() {
	var all, sampled int64
	for i, f := range g.files {
		all += f.size
		if i < g.scanned {
			sampled += f.size
		}
	}
	if sampled == 0 || sampled == all {
		return
	}
	ratio := float64(all) / float64(sampled)
	raw, scaled := 0, 0
	for _, f := range g.files[:g.scanned] {
		for _, d := range slices.SortedFunc(maps.Keys(f.lines), time.Time.Compare) {
			raw += f.lines[d]
			next := int(math.Round(float64(raw) * ratio))
			f.lines[d] = next - scaled
			scaled = next
		}
	}
}

type commit struct {
	age int // days before the reference date
	fix bool
}

// tally counts each commit once per file set.
type tally struct {
	commits []commit
	seen    []int
	round   int
}

func (t *tally) summarize(name string, merged int, files []*file) model.Summary {
	t.round++
	s := model.Summary{Name: name, Merged: merged, Files: len(files), Lines: map[time.Time]int{}}
	for _, f := range files {
		for d, n := range f.lines {
			s.Lines[d] += n
		}
		if o := s.Oldest; !f.oldest.IsZero() && (o.Path == "" || cmp.Or(f.oldest.Compare(o.Date), cmp.Compare(f.path, o.Path)) < 0) {
			s.Oldest = model.FossilCandidate{Path: f.path, Date: f.oldest}
		}
		for _, i := range f.commits {
			if t.seen[i] == t.round {
				continue
			}
			t.seen[i] = t.round
			c := t.commits[i]
			s.Commits12m++
			if c.age < 91 {
				s.Commits90d++
			}
			if c.age < 30 {
				s.Commits30d++
				if c.fix {
					s.Fixes30d++
				}
			}
		}
	}
	return s
}

// unit is a candidate cell. lines is zero when none of its files were scanned.
type unit struct {
	name  string
	files []*file
	lines int
}

func units(files []*file, name func(*file) string) []unit {
	index := map[string]int{}
	var out []unit
	for _, f := range files {
		n := name(f)
		i, ok := index[n]
		if !ok {
			i = len(out)
			index[n] = i
			out = append(out, unit{name: n})
		}
		out[i].files = append(out[i].files, f)
	}
	for i := range out {
		out[i].lines = lineCount(out[i].files)
	}
	slices.SortFunc(out, func(a, b unit) int {
		return cmp.Or(cmp.Compare(b.lines, a.lines), cmp.Compare(a.name, b.name))
	})
	return out
}

func merge(us []unit) (files []*file) {
	for _, u := range us {
		files = append(files, u.files...)
	}
	return files
}

// subUnits breaks a Module into the next path segments. A segment that holds
// most of the Module is opened one more level.
func subUnits(module string, files []*file) []unit {
	open := map[string]bool{}
	name := func(f *file) string {
		rel, ok := f.path, true
		if module != rootModule {
			if rel, ok = strings.CutPrefix(f.path, module+"/"); !ok {
				rel = path.Base(f.path)
			}
		}
		end := 0
		for {
			i := strings.IndexByte(rel[end:], '/')
			if i < 0 {
				return rel
			}
			if end += i; !open[rel[:end]] {
				return rel[:end]
			}
			end++
		}
	}
	for {
		us := units(files, name)
		if len(us[0].files) == 1 || us[0].lines*5 < lineCount(files)*3 {
			return us
		}
		open[us[0].name] = true
	}
}

// cells keeps the largest units and folds the rest into one. Units without
// scanned lines only contribute their activity.
func (t *tally) cells(us []unit) []model.SubCellSummary {
	visible := slices.IndexFunc(us, func(u unit) bool { return u.lines == 0 })
	if visible < 0 {
		visible = len(us)
	}
	named := visible
	if visible > model.GridDepth {
		named = model.GridDepth - 1
	}
	var out []model.SubCellSummary
	for _, u := range us[:named] {
		out = append(out, t.summarize(u.name, 0, u.files))
	}
	if named < visible {
		rest := us[named:]
		out = append(out, t.summarize(fmt.Sprintf("+%d more", len(rest)), len(rest), merge(rest)))
	}
	return out
}

// modules turns the measured groups into at most MaxColumns Modules, largest
// first, with the small ones folded into "other".
func modules(groups []*group, t tally) []model.ModuleSummary {
	var us []unit
	total := 0
	for _, g := range groups {
		if g.scanned == 0 {
			continue
		}
		g.scale()
		if n := lineCount(g.files); n > 0 {
			us = append(us, unit{g.name, g.files, n})
			total += n
		}
	}
	slices.SortFunc(us, func(a, b unit) int {
		return cmp.Or(cmp.Compare(b.lines, a.lines), cmp.Compare(a.name, b.name))
	})
	named := 0
	for named < len(us) && named < model.MaxColumns-1 && (named < 3 || float64(us[named].lines) >= .0075*float64(total)) {
		named++
	}
	if named == len(us)-1 {
		named++
	}
	var out []model.ModuleSummary
	for _, u := range us[:named] {
		out = append(out, model.ModuleSummary{Summary: t.summarize(u.name, 0, u.files), SubCells: t.cells(subUnits(u.name, u.files))})
	}
	if rest := us[named:]; len(rest) > 0 {
		out = append(out, model.ModuleSummary{Summary: t.summarize("other", len(rest), merge(rest)), SubCells: t.cells(rest)})
	}
	return out
}
