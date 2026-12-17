package geology

import (
	"cmp"
	"slices"
	"strings"

	"github.com/hashi-yu/git-strata/internal/model"
)

// maxFocalKinds keeps a chart readable. A Volcano and its MagmaChamber count once.
const maxFocalKinds = 4

// focalRules is the whole Landmark policy. Rules run in priority order, each
// find returns its candidates best first, and the caps are applied in focal.
var focalRules = []struct {
	kind model.LandmarkKind
	cap  int
	find func(p model.ChartPlan) []model.Landmark
}{
	{model.LandmarkVolcano, 2, volcanoes},
	{model.LandmarkFault, 1, faults},
	{model.LandmarkGeyser, 1, geysers},
	{model.LandmarkSurveyRig, 1, rigs},
	{model.LandmarkCornerstone, 1, cornerstones},
	{model.LandmarkFossil, 2, fossils},
	{model.LandmarkSurveyFlag, 1, flags},
}

// focal places the headline Landmarks. Later rules see the earlier choices in p.
func focal(p model.ChartPlan) []model.Landmark {
	p.Landmarks = nil
	kinds := 0
	for _, r := range focalRules {
		if kinds == maxFocalKinds {
			break
		}
		found := r.find(p)
		if len(found) == 0 {
			continue
		}
		kinds++
		for _, l := range found[:min(r.cap, len(found))] {
			l.Kind = r.kind
			p.Landmarks = append(p.Landmarks, l)
		}
		if r.kind == model.LandmarkVolcano {
			p.Landmarks = append(p.Landmarks, model.Landmark{Kind: model.LandmarkMagmaChamber, Column: found[0].Column})
		}
	}
	return p.Landmarks
}

// young repositories show where they started; older ones have Fossils.
func young(p model.ChartPlan) bool { return p.SpanDays < 365 }

// primaryVolcano returns the Column cut open by the front wall, or -1.
func primaryVolcano(p model.ChartPlan) int {
	for _, l := range p.Find(model.LandmarkMagmaChamber) {
		return l.Column
	}
	return -1
}

func has(ls []model.Landmark, column int) bool {
	return slices.ContainsFunc(ls, func(l model.Landmark) bool { return l.Column == column })
}

// volcanoes are the Modules with at least half the commits of the busiest one.
// The first is sliced by the front wall; the others erupt behind it.
func volcanoes(p model.ChartPlan) []model.Landmark {
	if p.Biome != model.BiomeVolcanic {
		return nil
	}
	busiest := 1
	for _, c := range p.Columns {
		if c.Merged == 0 {
			busiest = max(busiest, c.Commits30d)
		}
	}
	var out []model.Landmark
	for x, c := range p.Columns {
		if c.Merged == 0 && 2*c.Commits30d >= busiest {
			out = append(out, model.Landmark{Column: x})
		}
	}
	slices.SortStableFunc(out, func(a, b model.Landmark) int {
		return cmp.Compare(p.Columns[b.Column].Commits30d, p.Columns[a.Column].Commits30d)
	})
	for i := range out {
		if i > 0 {
			out[i].Row = busiestRow(p.Grid[out[i].Column])
		}
	}
	return out
}

// busiestRow picks the most active real cell behind the front wall.
func busiestRow(rows []model.TerrainCell) int {
	best := 1
	for z := 2; z < len(rows); z++ {
		a, b := rows[z], rows[best]
		if cmp.Or(cmp.Compare(min(1, b.Merged), min(1, a.Merged)), cmp.Compare(a.Commits30d, b.Commits30d)) > 0 {
			best = z
		}
	}
	return best
}

func faults(p model.ChartPlan) []model.Landmark {
	var out []model.Landmark
	for x, c := range p.Columns {
		if len(p.Columns) > 1 && x != primaryVolcano(p) && c.Merged == 0 && c.Commits30d >= 10 && c.FixRatio >= .55 {
			out = append(out, model.Landmark{Column: x})
		}
	}
	crowded := func(l model.Landmark) int { // leave Volcano and test Modules alone when another one qualifies
		if has(p.Find(model.LandmarkVolcano), l.Column) || isTest(p.Columns[l.Column].Name) {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(out, func(a, b model.Landmark) int {
		return cmp.Or(cmp.Compare(crowded(a), crowded(b)), cmp.Compare(p.Columns[b.Column].FixRatio, p.Columns[a.Column].FixRatio))
	})
	return out
}

func geysers(p model.ChartPlan) []model.Landmark {
	if !young(p) || p.SpanDays < 7 || len(p.Find(model.LandmarkVolcano)) > 0 {
		return nil
	}
	total, best := 0, -1
	for x, c := range p.Columns {
		total += c.Commits30d
		if c.Merged == 0 && (best < 0 || c.Commits30d > p.Columns[best].Commits30d) {
			best = x
		}
	}
	if best < 0 || p.Columns[best].Commits30d < 5 || 3*p.Columns[best].Commits30d < total {
		return nil
	}
	return []model.Landmark{{Column: best}}
}

func isTest(name string) bool {
	parts := strings.Split(strings.ToLower(name), "/")
	for _, s := range parts {
		switch s {
		case "test", "tests", "testing", "testdata", "spec", "specs", "e2e", "__tests__":
			return true
		}
	}
	base := parts[len(parts)-1]
	return strings.Contains(base, "_test.") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.")
}

// rigs prefer a test Module, then a Module whose front cell is a test.
func rigs(p model.ChartPlan) []model.Landmark {
	var out []model.Landmark
	rank := make([]int, len(p.Columns))
	for x, c := range p.Columns {
		switch broken := has(p.Find(model.LandmarkFault), x); {
		case isTest(c.Name):
			if broken {
				rank[x] = 2
			}
		case isTest(p.Grid[x][0].Name) && !broken && x != primaryVolcano(p):
			rank[x] = 1
		default:
			continue
		}
		out = append(out, model.Landmark{Column: x})
	}
	slices.SortStableFunc(out, func(a, b model.Landmark) int {
		return cmp.Or(cmp.Compare(rank[a.Column], rank[b.Column]), cmp.Compare(p.Columns[b.Column].Lines, p.Columns[a.Column].Lines))
	})
	return out
}

func cornerstones(p model.ChartPlan) []model.Landmark {
	if !young(p) {
		return nil
	}
	return oldestFirst(p, func(x int) model.FossilCandidate { return p.Columns[x].Oldest })
}

// fossils lie in the front wall, so only the code cut by that wall counts.
func fossils(p model.ChartPlan) []model.Landmark {
	if young(p) {
		return nil
	}
	out := oldestFirst(p, func(x int) model.FossilCandidate { return p.Grid[x][0].Oldest })
	for i := range out {
		out[i].Trilobite = i == 1
	}
	return out
}

func oldestFirst(p model.ChartPlan, oldest func(x int) model.FossilCandidate) []model.Landmark {
	var out []model.Landmark
	for x, c := range p.Columns {
		if c.Merged == 0 && x != primaryVolcano(p) && oldest(x).Path != "" {
			out = append(out, model.Landmark{Column: x})
		}
	}
	slices.SortFunc(out, func(a, b model.Landmark) int {
		m, n := oldest(a.Column), oldest(b.Column)
		return cmp.Or(m.Date.Compare(n.Date), cmp.Compare(m.Path, n.Path))
	})
	return out
}

func flags(p model.ChartPlan) []model.Landmark {
	if p.Biome != model.BiomeMeadow {
		return nil
	}
	var out []model.Landmark
	for x, rows := range p.Grid {
		for z, c := range rows {
			if c.Merged == 0 {
				out = append(out, model.Landmark{Column: x, Row: z})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b model.Landmark) int {
		return cmp.Compare(p.Grid[b.Column][b.Row].Height, p.Grid[a.Column][a.Row].Height)
	})
	return out
}

// groundcover dresses the Biome. It never competes with the focal Landmarks.
func groundcover(p model.ChartPlan) []model.Landmark {
	var out []model.Landmark
	switch p.Biome {
	case model.BiomeMeadow:
		kind := model.LandmarkSaplings
		if p.SpanDays < 7 {
			kind = model.LandmarkSprouts
		}
		out = append(out, model.Landmark{Kind: kind})
	case model.BiomeArid:
		out = append(out, model.Landmark{Kind: model.LandmarkCacti})
	case model.BiomeAlpine:
		for x, rows := range p.Grid {
			for z, c := range rows {
				if c.Idle {
					out = append(out, model.Landmark{Kind: model.LandmarkGlacier, Column: x, Row: z})
				}
			}
		}
		out = append(out, model.Landmark{Kind: model.LandmarkForest})
	default:
		out = append(out, model.Landmark{Kind: model.LandmarkForest})
	}
	return out
}
