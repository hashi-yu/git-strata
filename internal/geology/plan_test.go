package geology

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hashi-yu/git-strata/internal/model"
)

var asOf = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

func ago(days int) time.Time { return asOf.AddDate(0, 0, -days) }

// cell builds a sub-Module from (age in days, lines) pairs.
func cell(name string, commits, fixes int, ages ...[2]int) model.SubCellSummary {
	c := model.SubCellSummary{Name: name, Files: 1, Lines: map[time.Time]int{}, Commits30d: commits, Commits90d: commits, Commits12m: commits, Fixes30d: fixes}
	oldest := 0
	for _, a := range ages {
		c.Lines[ago(a[0])] += a[1]
		oldest = max(oldest, a[0])
	}
	c.Oldest = model.FossilCandidate{Path: name, Date: ago(oldest)}
	return c
}

func module(name string, cells ...model.SubCellSummary) model.ModuleSummary {
	m := model.ModuleSummary{SubCells: cells}
	m.Name = name
	m.Lines = map[time.Time]int{}
	for _, c := range cells {
		for d, n := range c.Lines {
			m.Lines[d] += n
		}
		m.Commits30d += c.Commits30d
		m.Commits90d += c.Commits90d
		m.Commits12m += c.Commits12m
		m.Fixes30d += c.Fixes30d
		if m.Oldest.Path == "" || c.Oldest.Date.Before(m.Oldest.Date) {
			m.Oldest = c.Oldest
		}
	}
	return m
}

func snapshot(span, idle, commits90d int, mods ...model.ModuleSummary) model.Snapshot {
	return model.Snapshot{RepoName: "demo", Modules: mods, Telemetry: model.Telemetry{
		AsOfDate: asOf, HeadDate: ago(idle), FirstDate: ago(span), CommitCount: 100, Commits30d: commits90d, Commits90d: commits90d,
	}}
}

func plan(s model.Snapshot) model.ChartPlan { return BuildPlan(s, model.DefaultConfig()) }

func TestBiomes(t *testing.T) {
	for name, c := range map[string]struct {
		s    model.Snapshot
		want model.Biome
	}{
		"dormant wins over everything":   {snapshot(10, 180, 999, module("a", cell("a", 0, 0, [2]int{5, 10}))), model.BiomeArid},
		"almost dormant":                 {snapshot(4000, 179, 0, module("a", cell("a", 0, 0, [2]int{4000, 10}))), model.BiomeAlpine},
		"small and young":                {snapshot(89, 0, 999, module("a", cell("a", 0, 0, [2]int{5, 9999}))), model.BiomeMeadow},
		"young but large":                {snapshot(89, 0, 300, module("a", cell("a", 0, 0, [2]int{5, 10000}))), model.BiomeVolcanic},
		"small but three months old":     {snapshot(90, 0, 10, module("a", cell("a", 0, 0, [2]int{5, 10}))), model.BiomeTemperate},
		"half of the lines over 3 years": {snapshot(3000, 0, 999, module("a", cell("a", 0, 0, [2]int{1096, 50}, [2]int{5, 50}))), model.BiomeAlpine},
		"young lines, busy":              {snapshot(3000, 0, 300, module("a", cell("a", 0, 0, [2]int{1095, 50}, [2]int{182, 50}))), model.BiomeVolcanic},
		"young lines, calm":              {snapshot(3000, 0, 299, module("a", cell("a", 0, 0, [2]int{1095, 50}, [2]int{182, 50}))), model.BiomeTemperate},
		"busy, but older lines":          {snapshot(3000, 0, 999, module("a", cell("a", 0, 0, [2]int{1095, 50}, [2]int{183, 50}))), model.BiomeTemperate},
	} {
		if p := plan(c.s); p.Biome != c.want || p.BiomeReason == "" {
			t.Errorf("%s: %s (%s), want %s", name, p.Biome, p.BiomeReason, c.want)
		}
	}
}

func TestErasAreUniversal(t *testing.T) {
	p := plan(snapshot(3000, 0, 0, module("a", cell("a", 0, 0,
		[2]int{0, 1}, [2]int{29, 1}, [2]int{30, 2}, [2]int{182, 2}, [2]int{183, 4}, [2]int{547, 4}, [2]int{548, 8}, [2]int{1095, 8},
		[2]int{1096, 16}, [2]int{2190, 16}, [2]int{2191, 32}, [2]int{9000, 32}, [2]int{-3, 1}))))
	for e, want := range []int{64, 32, 16, 8, 4, 3} { // a line newer than the reference date is Topsoil
		if got := p.EraShares[e].Lines; got != want {
			t.Errorf("%s: %d lines, want %d", p.EraShares[e].Name, got, want)
		}
	}
	if p.TotalLines != 127 {
		t.Error(p.TotalLines)
	}
	for k := 1; k < len(p.Strata); k++ {
		if p.Strata[k].Era < p.Strata[k-1].Era {
			t.Error("Strata must run from old to young")
		}
	}
}

func TestOneDayOldRepoHasOneBand(t *testing.T) {
	for name, days := range map[string][][2]int{
		"one day":                {{0, 100}},
		"one commit day earlier": {{1, 100}},
		"across a week boundary": {{3, 40}, {4, 60}}, // Sunday and Monday, different ISO weeks
	} {
		p := plan(snapshot(4, 0, 12, module("a", cell("a", 5, 0, days...)), module("b", cell("b", 5, 0, days[0]))))
		if p.Ribbons != model.RibbonNone || len(p.Strata) != 1 || p.Strata[0].Era != model.EraTopsoil || p.Strata[0].Ribbon {
			t.Errorf("%s: %q %+v", name, p.Ribbons, p.Strata)
		}
	}
}

func TestRibbonsUseRealWeeks(t *testing.T) {
	// 2026-12-17 is a Thursday in ISO week 51.
	p := plan(snapshot(37, 0, 40,
		module("early", cell("a", 1, 0, [2]int{36, 50}, [2]int{24, 50})),
		module("late", cell("b", 1, 0, [2]int{10, 30}, [2]int{3, 10}, [2]int{0, 60}))))
	if p.Ribbons != model.RibbonWeeks {
		t.Fatalf("%q", p.Ribbons)
	}
	var got []string
	for _, b := range p.Strata {
		got = append(got, fmt.Sprintf("%s:%d:%v", b.Label, b.Lines, b.Ribbon))
	}
	if want := []string{"1–6mo:50:false", "W48:50:true", "W50:30:true", "W51:70:true"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	// Each Column keeps its own dates instead of a repository-wide average.
	for x, c := range p.Columns {
		h := p.Grid[x][0].Horizons
		old := h[2] // share of the sandstone and W48
		if c.Name == "early" && old != 1 || c.Name == "late" && old != 0 {
			t.Errorf("%s: %v", c.Name, h)
		}
	}
}

func TestRibbonsUseMonths(t *testing.T) {
	p := plan(snapshot(270, 0, 400, module("a", cell("a", 1, 0, [2]int{5, 900}, [2]int{20, 900}, [2]int{45, 900}, [2]int{80, 900}, [2]int{100, 5}, [2]int{200, 900}))))
	var got []string
	for _, b := range p.Strata {
		got = append(got, b.Label)
	}
	if want := []string{"6–18mo", "2–4", "1–2", "2–4w", "0–2w"}; p.Ribbons != model.RibbonMonths || !reflect.DeepEqual(got, want) {
		t.Fatalf("%q %v, want %v", p.Ribbons, got, want)
	}
	if mature := plan(snapshot(366, 0, 400, module("a", cell("a", 1, 0, [2]int{5, 900}, [2]int{20, 900})))); mature.Ribbons != model.RibbonNone {
		t.Fatal("a mature repository has no Ribbons")
	}
}

func TestMergedCellNeverTowers(t *testing.T) {
	rest := cell("+90 more", 99, 0, [2]int{5, 900_000})
	rest.Merged = 90
	p := plan(snapshot(600, 0, 0,
		module("a", cell("big", 1, 0, [2]int{5, 4000}), cell("mid", 2, 0, [2]int{5, 1000}), cell("small", 3, 0, [2]int{5, 10}), rest),
		module("b", cell("only", 1, 0, [2]int{5, 100}))))
	for x, c := range p.Columns {
		if c.Name != "a" {
			continue
		}
		if c.Lines != 905_010 {
			t.Errorf("the label must keep every line, got %d", c.Lines)
		}
		heights := map[string]float64{}
		for _, g := range p.Grid[x] {
			heights[g.Name] = g.Height
			if g.Merged > 0 && g.Lines != 900_000 {
				t.Errorf("merged cell lost lines: %+v", g)
			}
		}
		if h := heights["+90 more"]; h >= heights["mid"] || h >= heights["big"] {
			t.Errorf("merged cell towers: %v", heights)
		}
		if heights["big"] != 1 {
			t.Errorf("the tallest real sub-Module must reach the summit: %v", heights)
		}
		if front := p.Grid[x][0]; front.Name != "small" {
			t.Errorf("front is %q, want the busiest real sub-Module", front.Name)
		}
	}
	for _, l := range p.PeakLabels {
		if strings.HasPrefix(l.Text, "+") {
			t.Errorf("peak names a merged cell: %+v", l)
		}
	}
}

func TestGridInvariants(t *testing.T) {
	for _, s := range []model.Snapshot{everything(365), everything(40), snapshot(5, 0, 1, module("a", cell("a", 1, 0, [2]int{1, 1})))} {
		p := plan(s)
		if len(p.Grid) != len(p.Columns) {
			t.Fatal("grid and Columns disagree")
		}
		lines := 0
		for x, rows := range p.Grid {
			if len(rows) != model.GridDepth {
				t.Fatalf("%d rows", len(rows))
			}
			lines += p.Columns[x].Lines
			for _, c := range rows {
				if !(c.Height > 0 && c.Height <= 1) || len(c.Horizons) != len(p.Strata)+1 || c.Horizons[0] != 0 || math.Abs(c.Horizons[len(p.Strata)]-1) > 1e-9 {
					t.Fatalf("%+v", c)
				}
				for k := 1; k < len(c.Horizons); k++ {
					if c.Horizons[k] < c.Horizons[k-1] {
						t.Fatalf("horizons cross: %v", c.Horizons)
					}
				}
			}
		}
		if lines != p.TotalLines {
			t.Errorf("Columns hold %d of %d lines", lines, p.TotalLines)
		}
	}
}

// everything qualifies for as many Landmarks as a snapshot can.
func everything(span int) model.Snapshot {
	old, fresh := [2]int{span, 300}, [2]int{4, 40_000}
	mods := []model.ModuleSummary{module("tests", cell("e2e", 60, 5, old, fresh))}
	for i := range 4 {
		mods = append(mods, module(fmt.Sprintf("hot%d", i), cell("a", 100-i, 0, old, fresh), cell("b", 90, 0, old, fresh), cell("c", 80, 0, fresh)))
	}
	for i := range 3 {
		mods = append(mods, module(fmt.Sprintf("broken%d", i), cell("a", 40, 30, old, fresh)))
	}
	return snapshot(span, 0, 900, mods...)
}

var focalKind = map[model.LandmarkKind]int{
	model.LandmarkVolcano: 2, model.LandmarkMagmaChamber: 1, model.LandmarkFault: 1, model.LandmarkGeyser: 1,
	model.LandmarkSurveyRig: 1, model.LandmarkCornerstone: 1, model.LandmarkFossil: 2, model.LandmarkSurveyFlag: 1,
}

// checkCaps fails when a plan breaks the Landmark policy and returns the count per kind.
func checkCaps(t *testing.T, p model.ChartPlan) map[model.LandmarkKind]int {
	t.Helper()
	count := map[model.LandmarkKind]int{}
	for _, l := range p.Landmarks {
		count[l.Kind]++
	}
	kinds := 0
	for kind, limit := range focalKind {
		if count[kind] > limit {
			t.Errorf("%d × %s, limit %d", count[kind], kind, limit)
		}
		if count[kind] > 0 && kind != model.LandmarkMagmaChamber {
			kinds++
		}
	}
	if kinds > 4 {
		t.Errorf("%d focal kinds: %v", kinds, count)
	}
	if count[model.LandmarkCornerstone] > 0 && count[model.LandmarkFossil] > 0 {
		t.Error("Cornerstone and Fossil are exclusive")
	}
	return count
}

func TestLandmarkCaps(t *testing.T) {
	young := plan(everything(300))
	if got := checkCaps(t, young); got[model.LandmarkVolcano] != 2 || got[model.LandmarkMagmaChamber] != 1 || got[model.LandmarkFault] != 1 || got[model.LandmarkSurveyRig] != 1 || got[model.LandmarkCornerstone] != 1 || got[model.LandmarkGeyser] != 0 {
		t.Errorf("%v", got)
	}
	primary := young.Find(model.LandmarkMagmaChamber)[0].Column
	if young.Columns[primary].Name != "hot0" || young.Find(model.LandmarkFault)[0].Column == primary {
		t.Errorf("primary Volcano at %s, Landmarks %+v", young.Columns[primary].Name, young.Landmarks)
	}
	if fault, rig := young.Find(model.LandmarkFault)[0].Column, young.Find(model.LandmarkSurveyRig)[0].Column; fault == rig || young.Columns[rig].Name != "tests" {
		t.Errorf("Fault at %d, Survey rig at %d", fault, rig)
	}
	for _, v := range young.Find(model.LandmarkVolcano) {
		if (v.Row == 0) != (v.Column == primary) {
			t.Errorf("only the primary Volcano is cut by the front wall: %+v", v)
		}
	}

	mature := plan(everything(365))
	if got := checkCaps(t, mature); got[model.LandmarkFossil] != 2 || got[model.LandmarkCornerstone] != 0 {
		t.Errorf("%v", got)
	}
	if f := mature.Find(model.LandmarkFossil); f[0].Trilobite || !f[1].Trilobite {
		t.Errorf("%+v", f)
	}

	cfg := model.DefaultConfig()
	cfg.Diorama = model.DioramaMinimal
	if p := BuildPlan(everything(300), cfg); len(p.Landmarks) != 0 {
		t.Errorf("minimal chart has %+v", p.Landmarks)
	}
}

func TestFocalPriorityInMeadow(t *testing.T) {
	// Fault, Geyser, Survey rig, Cornerstone and Survey flag all qualify.
	crowded := snapshot(40, 0, 60,
		module("core", cell("a", 40, 0, [2]int{4, 900}, [2]int{39, 100})),
		module("api", cell("b", 12, 10, [2]int{4, 300})),
		module("tests", cell("c", 3, 0, [2]int{4, 200})))
	p := plan(crowded)
	got := checkCaps(t, p)
	if p.Biome != model.BiomeMeadow || got[model.LandmarkFault] != 1 || got[model.LandmarkGeyser] != 1 || got[model.LandmarkSurveyRig] != 1 || got[model.LandmarkCornerstone] != 1 {
		t.Fatalf("%s %v", p.Biome, got)
	}
	if got[model.LandmarkSurveyFlag] != 0 {
		t.Error("the Survey flag is fifth in line and must give way")
	}
	calm := plan(snapshot(40, 0, 60, crowded.Modules[0], module("web", cell("b", 3, 0, [2]int{4, 300}))))
	if got := checkCaps(t, calm); got[model.LandmarkSurveyFlag] != 1 || got[model.LandmarkGeyser] != 1 {
		t.Errorf("%v", got)
	}
	if f := calm.Find(model.LandmarkSurveyFlag)[0]; calm.Grid[f.Column][f.Row].Height != 1 {
		t.Errorf("Survey flag on %+v", f)
	}
}

func TestGeyserConditions(t *testing.T) {
	two := func(a, b int) []model.ModuleSummary {
		return []model.ModuleSummary{module("a", cell("a", a, 0, [2]int{1, 50})), module("b", cell("b", b, 0, [2]int{1, 50})), module("c", cell("c", b, 0, [2]int{1, 50})), module("d", cell("d", b, 0, [2]int{1, 50}))}
	}
	for name, c := range map[string]struct {
		s    model.Snapshot
		want int
	}{
		"burst in one Module": {snapshot(7, 0, 50, two(10, 5)...), 1},
		"too new":             {snapshot(6, 0, 50, two(10, 5)...), 0},
		"evenly spread":       {snapshot(30, 0, 50, two(10, 8)...), 0},
		"hardly any commits":  {snapshot(30, 0, 50, two(4, 0)...), 0},
		"a mature repository": {snapshot(365, 0, 50, two(10, 5)...), 0},
	} {
		if got := len(plan(c.s).Find(model.LandmarkGeyser)); got != c.want {
			t.Errorf("%s: %d Geysers", name, got)
		}
	}
}

func TestGroundcover(t *testing.T) {
	lines := func(age int) model.ModuleSummary { return module("a", cell("a", 0, 0, [2]int{age, 100})) }
	idle := cell("idle", 0, 0, [2]int{1500, 100})
	busy := cell("busy", 3, 0, [2]int{1500, 100})
	for name, c := range map[string]struct {
		s    model.Snapshot
		want model.LandmarkKind
		n    int
	}{
		"first week":       {snapshot(6, 0, 1, lines(1)), model.LandmarkSprouts, 1},
		"second week":      {snapshot(7, 0, 1, lines(1)), model.LandmarkSaplings, 1},
		"dormant":          {snapshot(900, 200, 0, lines(900)), model.LandmarkCacti, 1},
		"steady":           {snapshot(900, 0, 0, lines(900)), model.LandmarkForest, 1},
		"idle alpine rows": {snapshot(1500, 0, 0, module("a", idle, busy)), model.LandmarkGlacier, 2},
	} {
		if got := len(plan(c.s).Find(c.want)); got != c.n {
			t.Errorf("%s: %d × %s, want %d", name, got, c.want, c.n)
		}
	}
}

func TestLargestModulesStandInTheMiddle(t *testing.T) {
	var mods []model.ModuleSummary
	for i, n := range []int{900, 800, 100, 90, 80, 70} {
		mods = append(mods, module(fmt.Sprint(n), cell(fmt.Sprint(i), 0, 0, [2]int{5, n})))
	}
	other := module("other", cell("x", 0, 0, [2]int{5, 5000}))
	other.Merged = 3
	var names []string
	for _, c := range plan(snapshot(500, 0, 0, append(mods, other)...)).Columns {
		names = append(names, c.Name)
	}
	first, last := names[0], names[len(names)-1]
	if len(names) != 7 || last != "100" || first == "900" || first == "800" {
		t.Errorf("%v", names)
	}
}

func TestPlanIsDeterministic(t *testing.T) {
	want := plan(everything(40))
	for range 20 { // map iteration order changes between runs
		if got := plan(everything(40)); !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v\n%+v", got, want)
		}
	}
}
