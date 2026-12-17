// Package geology turns a scanned Snapshot into a ChartPlan. It is pure: the
// same Snapshot and Config always give the same plan.
package geology

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hashi-yu/git-strata/internal/model"
)

// eras is the universal scale. An era holds lines younger than `under` days.
var eras = [model.EraCount]struct {
	name, span string
	under      int
}{
	{"Precambrian", "6y+", math.MaxInt},
	{"Metamorphic", "3–6y", 2191},
	{"Mid shale", "1.5–3y", 1096},
	{"Sedimentary", "6–18mo", 548},
	{"Young sandstone", "1–6mo", 183},
	{"Topsoil", "<1mo", 30},
}

func eraOf(age int) model.AgeEra {
	for e := model.EraTopsoil; e > 0; e-- {
		if age < eras[e].under {
			return e
		}
	}
	return model.EraPrecambrian
}

func daysBetween(from, to time.Time) int {
	return max(0, int(model.Day(to).Sub(model.Day(from)).Hours()/24))
}

// classify returns the Biome and the fact that decided it. Rules run in order.
func classify(p model.ChartPlan) (model.Biome, string) {
	share := func(es ...model.AgeEra) (sum float64) {
		for _, e := range es {
			sum += p.EraShares[e].Share
		}
		return sum
	}
	old := share(model.EraPrecambrian, model.EraMetamorphic)
	young := share(model.EraYoungSandstone, model.EraTopsoil)
	t := p.Telemetry
	settled := fmt.Sprintf("%.0f%% of lines 3y+ · %d/12 mo", old*100, t.ActiveMonths12m)
	switch {
	case p.IdleDays >= 180:
		return model.BiomeArid, fmt.Sprintf("idle %d days", p.IdleDays)
	case p.SpanDays < 90 && p.TotalLines < 10_000:
		age := fmt.Sprintf("%d weeks old", p.SpanDays/7)
		switch {
		case p.SpanDays == 0:
			age = "first day"
		case p.SpanDays == 1:
			age = "1 day old"
		case p.SpanDays < 14:
			age = fmt.Sprintf("%d days old", p.SpanDays)
		}
		return model.BiomeMeadow, fmt.Sprintf("%s · %s commits", age, model.Abbrev(t.CommitCount))
	case old >= .5:
		return model.BiomeAlpine, settled
	case young >= .5 && t.Commits90d >= 300:
		return model.BiomeVolcanic, fmt.Sprintf("%s commits/30d · %.0f%% <6mo", model.Abbrev(t.Commits30d), young*100)
	}
	return model.BiomeTemperate, settled
}

// BuildPlan lays the Snapshot out as a terrain grid.
func BuildPlan(s model.Snapshot, cfg model.Config) model.ChartPlan {
	t := s.Telemetry
	p := model.ChartPlan{
		RepoName:  s.RepoName,
		Title:     cmp.Or(cfg.Title, s.RepoName),
		Theme:     cfg.Theme,
		Diorama:   cfg.Diorama,
		Width:     cfg.Width,
		Telemetry: t,
		SpanDays:  daysBetween(t.FirstDate, t.AsOfDate),
		IdleDays:  daysBetween(t.HeadDate, t.AsOfDate),
	}
	days := map[time.Time]int{}
	for _, m := range s.Modules {
		for d, n := range m.Lines {
			days[d] += n
			p.TotalLines += n
		}
	}
	for e, def := range eras {
		p.EraShares[e] = model.EraSummary{Era: model.AgeEra(e), Name: def.name, Range: def.span}
	}
	for d, n := range days {
		p.EraShares[eraOf(daysBetween(d, t.AsOfDate))].Lines += n
	}
	for e := range p.EraShares {
		p.EraShares[e].Share = float64(p.EraShares[e].Lines) / float64(max(1, p.TotalLines))
	}
	p.Biome, p.BiomeReason = classify(p)

	var bed map[time.Time]int
	p.Ribbons, p.Strata, bed = strata(days, t.AsOfDate, p.SpanDays)
	mods := arrange(s.Modules)
	for _, m := range mods {
		p.Columns = append(p.Columns, model.Column{
			Name: m.Name, Merged: m.Merged, Lines: m.TotalLines(), Commits30d: m.Commits30d, Fixes30d: m.Fixes30d,
			FixRatio: float64(m.Fixes30d) / float64(max(1, m.Commits30d)), Oldest: m.Oldest,
		})
	}
	p.Grid = terrain(mods, len(p.Strata), bed)
	if n := len(p.Grid); n > 0 {
		for _, u := range fronts(p.Grid[n-1]) {
			p.RightDepthLabels = append(p.RightDepthLabels, u.Name)
		}
	}
	p.PeakLabels = peaks(p.Grid)
	if p.Diorama == model.DioramaPlayful {
		p.Landmarks = append(focal(p), groundcover(p)...)
	}
	return p
}

// arrange puts the major Modules in the middle with small ones as saddles. The
// largest of the rest takes the right flank, where the side wall shows its depth.
func arrange(modules []model.ModuleSummary) []model.ModuleSummary {
	size := map[string]int{}
	for _, m := range modules {
		size[m.Name] = m.TotalLines()
	}
	cols := slices.Clone(modules)
	slices.SortFunc(cols, func(a, b model.ModuleSummary) int {
		return cmp.Or(cmp.Compare(min(1, a.Merged), min(1, b.Merged)), cmp.Compare(size[b.Name], size[a.Name]), cmp.Compare(a.Name, b.Name))
	})
	majors := 0
	for majors < min(4, len(cols)) && cols[majors].Merged == 0 && 2*size[cols[majors].Name] >= size[cols[0].Name] {
		majors++
	}
	rest := slices.Clone(cols[majors:])
	var flank []model.ModuleSummary
	if len(rest) > 0 && rest[0].Merged == 0 {
		flank, rest = rest[:1:1], rest[1:]
	}
	smallest := func() (out []model.ModuleSummary) {
		if len(rest) <= 2 {
			return nil
		}
		i := len(rest) - 1
		if rest[i].Merged > 0 {
			i--
		}
		out = rest[i : i+1 : i+1]
		rest = slices.Delete(slices.Clone(rest), i, i+1)
		return out
	}
	var core []model.ModuleSummary
	for i, m := range cols[:majors] {
		one := []model.ModuleSummary{m}
		switch {
		case i == 0:
			core = one
		case i%2 == 1:
			core = slices.Concat(core, smallest(), one)
		default:
			core = slices.Concat(one, smallest(), core)
		}
	}
	for i, m := range rest {
		core = slices.Insert(core, i%2*len(core), m)
	}
	return append(core, flank...)
}

// plateau caps a merged "+n more" cell below the second tallest real sub-Module
// of its Column, so a heap of small files reads as a saddle, never as a peak.
const plateau = .8

func terrain(mods []model.ModuleSummary, bands int, bed map[time.Time]int) [][]model.TerrainCell {
	summit, hot, grown := 1, 1, 1
	for _, m := range mods {
		for _, c := range m.SubCells {
			if c.Merged == 0 {
				summit = max(summit, c.TotalLines())
			}
			hot = max(hot, c.Commits30d)
			grown = max(grown, c.Commits12m)
		}
	}
	grid := make([][]model.TerrainCell, len(mods))
	for x, m := range mods {
		units := make([]model.TerrainCell, len(m.SubCells))
		var named []float64
		for i, c := range m.SubCells {
			u := model.TerrainCell{
				Name: c.Name, Merged: c.Merged, Lines: c.TotalLines(), Horizons: make([]float64, bands+1),
				Commits30d: c.Commits30d,
				Heat:       float64(c.Commits30d) / float64(hot),
				Growth:     math.Sqrt(float64(c.Commits12m) / float64(grown)),
				Idle:       c.Commits12m == 0,
				Oldest:     c.Oldest,
			}
			per := make([]int, bands)
			for d, n := range c.Lines {
				per[bed[d]] += n
			}
			sum := 0
			for k, n := range per {
				sum += n
				u.Horizons[k+1] = float64(sum) / float64(max(1, u.Lines))
			}
			u.Height = math.Sqrt(float64(u.Lines) / float64(summit))
			if c.Merged == 0 {
				named = append(named, u.Height)
			}
			units[i] = u
		}
		slices.Sort(named)
		for i := range units {
			if units[i].Merged > 0 && len(named) > 0 {
				units[i].Height = min(units[i].Height, plateau*named[max(0, len(named)-2)])
			}
		}
		order(units)
		for i := range units {
			units[i].Unit = i
		}
		for z := range model.GridDepth {
			grid[x] = append(grid[x], units[z*len(units)/model.GridDepth])
		}
	}
	return grid
}

// order puts the busiest sub-Module on the front wall and lets the rest rise
// towards the back.
func order(units []model.TerrainCell) {
	slices.SortFunc(units, func(a, b model.TerrainCell) int {
		return cmp.Or(cmp.Compare(a.Height, b.Height), cmp.Compare(a.Name, b.Name))
	})
	front := 0
	for i, u := range units {
		if u.Merged > 0 {
			continue
		}
		f := units[front]
		if f.Merged > 0 || cmp.Or(cmp.Compare(u.Commits30d, f.Commits30d), cmp.Compare(u.Growth, f.Growth)) > 0 {
			front = i
		}
	}
	u := units[front]
	copy(units[1:front+1], units[:front])
	units[0] = u
}

// fronts returns the first row of every sub-Module in a Column.
func fronts(rows []model.TerrainCell) (out []model.TerrainCell) {
	for z, c := range rows {
		if z == 0 || c.Unit != rows[z-1].Unit {
			out = append(out, c)
		}
	}
	return out
}

// peaks names the three tallest real sub-Modules, one per Column.
func peaks(grid [][]model.TerrainCell) []model.PeakLabel {
	type peak struct {
		model.PeakLabel
		height float64
	}
	var all []peak
	for x, rows := range grid {
		best := -1
		for z, c := range rows {
			if c.Merged == 0 && (best < 0 || c.Height > rows[best].Height) {
				best = z
			}
		}
		if best >= 0 {
			c := rows[best]
			all = append(all, peak{model.PeakLabel{Column: x, Row: best, Text: c.Name[strings.LastIndexByte(c.Name, '/')+1:], Lines: c.Lines}, c.Height})
		}
	}
	slices.SortFunc(all, func(a, b peak) int {
		return cmp.Or(cmp.Compare(b.height, a.height), cmp.Compare(a.Column, b.Column))
	})
	var out []model.PeakLabel
	for _, k := range all[:min(3, len(all))] {
		out = append(out, k.PeakLabel)
	}
	return out
}
