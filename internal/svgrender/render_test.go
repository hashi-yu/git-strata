package svgrender

import (
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashi-yu/git-strata/internal/geology"
	"github.com/hashi-yu/git-strata/internal/model"
)

var asOf = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

// world is a repository with the age, size and activity that lead to one Biome.
type world struct {
	span, idle, commits, size int
	ages                      []int
}

var worlds = map[model.Biome]world{
	model.BiomeVolcanic:  {300, 0, 900, 40_000, []int{3, 20, 50, 100, 250}},
	model.BiomeTemperate: {1500, 0, 60, 900, []int{3, 100, 400, 1400}},
	model.BiomeAlpine:    {5000, 0, 40, 900, []int{10, 1500, 3000, 4900}},
	model.BiomeArid:      {4000, 600, 0, 200, []int{700, 3900}},
	model.BiomeMeadow:    {40, 0, 60, 20, []int{1, 9, 16, 39}},
}

// snapshot builds cols Modules with four sub-Modules each, the last one merged.
func (w world) snapshot(cols int) model.Snapshot {
	s := model.Snapshot{RepoName: "demo", Telemetry: model.Telemetry{
		HeadSHA: "abcdef01", AsOfDate: asOf, HeadDate: asOf.AddDate(0, 0, -w.idle), FirstDate: asOf.AddDate(0, 0, -w.span),
		CommitCount: 1234, Commits30d: w.commits, Commits90d: w.commits, ActiveMonths12m: 9, EligibleFiles: 100, ScannedFiles: 100,
	}}
	names := []string{"core", "api", "tests", "<web>&\x01", "docs", "tools/deep/internationalization", "ファイル", "x", "other"}
	for i := range cols {
		m := model.ModuleSummary{}
		m.Name, m.Files, m.Lines = names[i%len(names)], 4, map[time.Time]int{}
		for j := range 4 {
			c := model.SubCellSummary{Name: fmt.Sprintf("part%d", j), Files: 1, Lines: map[time.Time]int{}}
			for k, age := range w.ages {
				d := asOf.AddDate(0, 0, -age)
				c.Lines[d] = w.size * (1 + (i*3+j*5+k)%7) / (1 + i)
				m.Lines[d] += c.Lines[d]
				c.Oldest = model.FossilCandidate{Path: c.Name, Date: d}
			}
			if w.idle == 0 && (i+j)%3 > 0 {
				c.Commits30d = w.commits / (1 + i + j)
				c.Commits90d, c.Commits12m = c.Commits30d, c.Commits30d
				if i == 1 {
					c.Fixes30d = c.Commits30d
				}
			}
			m.Commits30d += c.Commits30d
			m.Commits12m += c.Commits12m
			m.Fixes30d += c.Fixes30d
			m.Oldest = c.Oldest
			m.SubCells = append(m.SubCells, c)
		}
		m.SubCells[3].Name, m.SubCells[3].Merged = "+7 more", 7
		s.Modules = append(s.Modules, m)
	}
	return s
}

var (
	allThemes = []model.ThemeName{model.ThemeEarth, model.ThemeObsidian, model.ThemeAtlas}
	allModes  = []model.DioramaMode{model.DioramaPlayful, model.DioramaMinimal}
	ids       = regexp.MustCompile(` id="([^"]*)"`)
	refs      = regexp.MustCompile(`(?:url\(#|href="#)([^)"]*)[)"]`)
	landmarks = regexp.MustCompile(`class="diorama-([a-z-]*)"`)
)

func render(s model.Snapshot, theme model.ThemeName, mode model.DioramaMode) (model.ChartPlan, string) {
	cfg := model.DefaultConfig()
	cfg.Theme, cfg.Diorama = theme, mode
	p := geology.BuildPlan(s, cfg)
	return p, Render(p)
}

// check asserts what every chart must satisfy and returns its element ids.
func check(t *testing.T, name, svg string) map[string]bool {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(svg))
	for {
		if _, err := d.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, bad := range []string{"NaN", "Inf", "%!", "<script", "<image", "http://www.w3.org/1999/xlink"} {
		if strings.Contains(svg, bad) {
			t.Errorf("%s contains %q", name, bad)
		}
	}
	if len(svg) > 95_000 {
		t.Errorf("%s is %d bytes", name, len(svg))
	}
	defined := map[string]bool{}
	for _, m := range ids.FindAllStringSubmatch(svg, -1) {
		if defined[m[1]] {
			t.Errorf("%s defines %s twice", name, m[1])
		}
		defined[m[1]] = true
	}
	for _, m := range refs.FindAllStringSubmatch(svg, -1) {
		if !defined[m[1]] {
			t.Errorf("%s points at missing id %s", name, m[1])
		}
	}
	return defined
}

func TestEveryBiomeThemeAndMode(t *testing.T) {
	owner := map[string]string{}
	for biome, w := range worlds {
		for _, theme := range allThemes {
			for _, mode := range allModes {
				name := fmt.Sprintf("%s/%s/%s", biome, theme, mode)
				p, svg := render(w.snapshotNamed(string(biome)), theme, mode)
				if p.Biome != biome {
					t.Fatalf("%s became %s", name, p.Biome)
				}
				for id := range check(t, name, svg) {
					if by := owner[id]; by != "" {
						t.Errorf("%s shares id %s with %s", name, id, by)
					}
					owner[id] = name
					if !strings.HasPrefix(id, fmt.Sprintf("gs-%s-%s-", theme, mode[:1])) {
						t.Errorf("%s has unscoped id %s", name, id)
					}
				}
				for range 3 {
					if _, again := render(w.snapshotNamed(string(biome)), theme, mode); again != svg {
						t.Fatalf("%s changes between runs", name)
					}
				}
				if strings.Contains(svg, ">"+string(biome)+"<") != (mode == model.DioramaPlayful) {
					t.Errorf("%s: wrong Biome stamp", name)
				}
				for _, e := range p.EraShares {
					if !strings.Contains(svg, ">"+e.Name+"<") {
						t.Errorf("%s: the age scale lacks %s", name, e.Name)
					}
				}
			}
		}
	}
}

func (w world) snapshotNamed(name string) model.Snapshot {
	s := w.snapshot(9)
	s.RepoName = name
	return s
}

// Every focal Landmark in the plan is drawn once, and nothing else is.
func TestLandmarksMatchPlan(t *testing.T) {
	ambient := []model.LandmarkKind{model.LandmarkForest, model.LandmarkGlacier, model.LandmarkCacti, model.LandmarkSaplings, model.LandmarkSprouts}
	drawn := map[model.LandmarkKind]bool{}
	for biome, w := range worlds {
		for _, mode := range allModes {
			for _, cols := range []int{2, 5, 9} {
				p, svg := render(w.snapshot(cols), model.ThemeEarth, mode)
				want, got := map[model.LandmarkKind]int{}, map[model.LandmarkKind]int{}
				for _, l := range p.Landmarks {
					if !slices.Contains(ambient, l.Kind) {
						want[l.Kind]++
						drawn[l.Kind] = true
					}
				}
				for _, m := range landmarks.FindAllStringSubmatch(svg, -1) {
					got[model.LandmarkKind(m[1])]++
				}
				if !maps.Equal(got, want) {
					t.Errorf("%s/%s/%d: drew %v, planned %v", biome, mode, cols, got, want)
				}
				if mode == model.DioramaMinimal && (len(got) > 0 || strings.Contains(svg, "<use")) {
					t.Errorf("%s: minimal chart has scenery", biome)
				}
			}
		}
	}
	for _, kind := range []model.LandmarkKind{model.LandmarkVolcano, model.LandmarkMagmaChamber, model.LandmarkFault, model.LandmarkGeyser, model.LandmarkSurveyRig, model.LandmarkCornerstone, model.LandmarkFossil, model.LandmarkSurveyFlag} {
		if !drawn[kind] {
			t.Errorf("no test world draws %s", kind)
		}
	}
}

func TestSmallGrids(t *testing.T) {
	for biome, w := range worlds {
		for _, cols := range []int{1, 2, 3} {
			_, svg := render(w.snapshot(cols), model.ThemeEarth, model.DioramaPlayful)
			check(t, fmt.Sprintf("%s with %d Columns", biome, cols), svg)
		}
	}
	day := asOf.AddDate(0, 0, -1)
	m := model.ModuleSummary{Summary: model.Summary{Name: "a", Files: 1, Lines: map[time.Time]int{day: 1}}}
	m.SubCells = []model.SubCellSummary{m.Summary}
	_, svg := render(model.Snapshot{RepoName: "one", Telemetry: model.Telemetry{AsOfDate: asOf, HeadDate: day, FirstDate: day, EligibleFiles: 1, ScannedFiles: 1}, Modules: []model.ModuleSummary{m}}, model.ThemeEarth, model.DioramaPlayful)
	check(t, "one line", svg)
}

// The cutaway walls meet at the front corner, also when a Fault drops the last Column.
func TestWallsMeetAtTheCorner(t *testing.T) {
	s := worlds[model.BiomeTemperate].snapshot(5)
	p, _ := render(s, model.ThemeEarth, model.DioramaPlayful)
	p.Landmarks = []model.Landmark{{Kind: model.LandmarkFault, Column: len(p.Columns) - 1}}
	svg := Render(p)
	walls := regexp.MustCompile(`<g transform="matrix\(([\d.-]+) ([\d.-]+) 0 1 ([\d.-]+) ([\d.-]+)\)"><path [^>]*d="M([\d.-]+) ([\d.-]+)l([\d.-]+) `).FindAllStringSubmatch(svg, 2)
	number := func(s string) (f float64) {
		fmt.Sscan(strings.Replace(s, ".", "0.", strings.Count(s[:1], ".")), &f)
		return f
	}
	// Both plinths start on the block's base line; side first, then front.
	corner := func(w []string, x float64) (float64, float64) {
		return number(w[3]) + number(w[1])*x, number(w[4]) + number(w[2])*x + number(w[6])
	}
	side, front := walls[0], regexp.MustCompile(`M([\d.-]+) (14)l`).FindAllStringSubmatch(svg, -1)
	x0, y0 := corner(side, number(side[5]))
	last := front[len(front)-1] // the dropped block's plinth starts at its left edge
	m := walls[1]
	right := number(last[1]) * float64(len(p.Columns)) / float64(len(p.Columns)-1)
	x1, y1 := number(m[3])+number(m[1])*right, number(m[4])+number(m[2])*right+number(last[2])
	if math.Abs(x0-x1) > .5 || math.Abs(y0-y1) > .5 {
		t.Errorf("side wall starts at %.1f,%.1f, front wall ends at %.1f,%.1f", x0, y0, x1, y1)
	}
}

// Two repositories with the same data still get different scenery, and a title
// change does not move anything.
func TestSceneryBelongsToTheRepository(t *testing.T) {
	ground := regexp.MustCompile(`<g transform="scale\(\.5\)".*?matrix`)
	scenery := func(repo, title string) string {
		s := worlds[model.BiomeAlpine].snapshot(6)
		s.RepoName = repo
		cfg := model.DefaultConfig()
		cfg.Title = title
		svg := Render(geology.BuildPlan(s, cfg))
		return refs.ReplaceAllString(ground.FindString(svg), "")
	}
	if scenery("ripgrep", "") == scenery("jq", "") {
		t.Error("two repositories share one landscape")
	}
	if scenery("jq", "") != scenery("jq", "A title") {
		t.Error("the title changed the landscape")
	}
}

func TestWidthScalesTheSameDrawing(t *testing.T) {
	p, svg := render(worlds[model.BiomeTemperate].snapshot(6), model.ThemeAtlas, model.DioramaPlayful)
	p.Width = 1660
	wide := Render(p)
	size := regexp.MustCompile(`viewBox="0 0 830 (\d+)" width="(\d+)" height="(\d+)"`)
	a, b := size.FindStringSubmatch(svg), size.FindStringSubmatch(wide)
	if a == nil || b == nil || a[1] != b[1] || a[1] != a[3] || b[2] != "1660" || b[3] != fmt.Sprint(2*atoi(a[1])) {
		t.Fatalf("%v %v", a, b)
	}
	if size.ReplaceAllString(svg, "") != size.ReplaceAllString(wide, "") {
		t.Error("width changed the drawing")
	}
}

func atoi(s string) (n int) {
	fmt.Sscan(s, &n)
	return n
}

// Ribbons must stay closer to their own era's colour than to any other.
func TestRibbonsKeepTheirEra(t *testing.T) {
	distance := func(a, b string) float64 {
		l, x, y := toLab(a)
		m, u, v := toLab(b)
		return (l-m)*(l-m) + (x-u)*(x-u) + (y-v)*(y-v)
	}
	for name, th := range themes {
		for _, era := range []model.AgeEra{model.EraYoungSandstone, model.EraTopsoil} {
			seen := map[string]bool{}
			for i := range 5 {
				c := th.bandColor(model.StratumBand{Era: era, Ribbon: true, Index: i, Of: 5})
				seen[c] = true
				for e, other := range th.bands {
					if model.AgeEra(e) != era && distance(c, other) <= distance(c, th.bands[era]) {
						t.Errorf("%s: Ribbon %d of era %d looks like era %d", name, i, era, e)
					}
				}
			}
			if len(seen) != 5 {
				t.Errorf("%s: Ribbons repeat a colour", name)
			}
		}
	}
}
